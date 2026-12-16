-- Scoped segment samples: aggregate size classes before computing SD/SE.
-- Missing members/NA are not zeros. Select one source representation per taxon.
CREATE FUNCTION reef_location_chart_samples(p_transect integer,p_charts text[])
RETURNS TABLE(chart_key text,key text,segment integer,value double precision)
LANGUAGE sql STABLE AS $samples$
WITH t AS MATERIALIZED (SELECT * FROM transect WHERE id=p_transect),
indicators AS MATERIALIZED (
 SELECT i.* FROM reef_chart_indicator i JOIN reef_chart_definition c USING(chart_key),t
 WHERE c.chart_key=ANY(p_charts) AND (
 (t.method='line' AND i.source IN ('substrate','morphology')) OR
 (t.method='belt_fish' AND c.chart_key IN ('fish_density','grouper_size','fish_size')) OR
 (t.method='belt_invert' AND c.chart_key IN ('invert_density','clam_size','impact_level')))
), points AS MATERIALIZED (
 SELECT p.segment,p.substrate_code FROM substrate_point p WHERE p.transect_id=p_transect AND p.substrate_layer='surface'
), belt AS MATERIALIZED (SELECT o.* FROM belt_observation o WHERE o.transect_id=p_transect),
variants AS (
 SELECT m.chart_key,m.key,m.variant,count(*) members,
 count(*) FILTER(WHERE EXISTS(SELECT 1 FROM belt b WHERE b.taxon_id=m.taxon_id)) present
 FROM reef_chart_taxon_member m JOIN indicators i USING(chart_key,key)
 GROUP BY m.chart_key,m.key,m.variant
), selected_variant AS (
 SELECT DISTINCT ON(chart_key,key) chart_key,key,variant FROM variants WHERE present=members ORDER BY chart_key,key,variant
), taxa AS (
 SELECT i.chart_key,i.key,s.segment,
 CASE WHEN count(m.taxon_id)>0 AND count(m.taxon_id) FILTER(WHERE (b.record_status='recorded' AND b.count IS NOT NULL) OR m.coefficient=0)=count(m.taxon_id)
 THEN sum(CASE WHEN m.coefficient=0 THEN 0 ELSE b.count*m.coefficient END)::float8 END value
 FROM indicators i CROSS JOIN generate_series(1,4) s(segment)
 LEFT JOIN selected_variant v USING(chart_key,key)
 LEFT JOIN reef_chart_taxon_member m ON m.chart_key=v.chart_key AND m.key=v.key AND m.variant=v.variant
 LEFT JOIN belt b ON b.taxon_id=m.taxon_id AND b.segment=s.segment
 WHERE i.source='taxa' GROUP BY i.chart_key,i.key,s.segment
), cover AS (
 SELECT i.chart_key,i.key,s.segment,
 CASE WHEN i.source='morphology' THEN
 CASE WHEN NOT EXISTS(SELECT 1 FROM points WHERE substrate_code='HC')
 THEN 100.0*count(p.substrate_code) FILTER(WHERE p.substrate_code=ANY(i.codes)) /
 NULLIF(count(p.substrate_code) FILTER(WHERE p.substrate_code IN ('HC-a','HC-b','HC-c')),0) END
 ELSE 100.0*count(p.substrate_code) FILTER(WHERE p.substrate_code=ANY(i.codes)) /
 NULLIF(count(p.substrate_code) FILTER(WHERE p.substrate_code<>'NA'),0) END::float8 value
 FROM indicators i CROSS JOIN generate_series(1,4) s(segment)
 LEFT JOIN points p ON p.segment=s.segment WHERE i.source IN ('substrate','morphology')
 GROUP BY i.chart_key,i.key,s.segment,i.codes,i.source
), impacts AS (
 SELECT i.chart_key,i.key,s.segment,CASE WHEN o.record_status='recorded' THEN
 CASE WHEN o.source_unit='level' THEN o.raw_value
 WHEN o.source_unit IS NULL AND NOT it.has_raw_count AND it.value_type='level' THEN o.raw_value
 ELSE o.derived_level END END::float8 value
 FROM indicators i CROSS JOIN generate_series(1,4) s(segment)
 LEFT JOIN impact_type it ON it.id=i.impact_type_id
 LEFT JOIN impact_observation_with_level o ON o.transect_id=p_transect AND o.impact_type_id=i.impact_type_id AND o.segment=s.segment
 WHERE i.source='impact'
)
SELECT * FROM taxa UNION ALL SELECT * FROM cover UNION ALL SELECT * FROM impacts;
$samples$;
