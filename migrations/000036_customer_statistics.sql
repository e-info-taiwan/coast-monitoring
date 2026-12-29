-- Compute only the selected transect. PL/pgSQL keeps the scoped query boundary:
-- PostgreSQL cannot inline the all-history aggregation ahead of the site filter.
CREATE OR REPLACE FUNCTION reef_transect_series(p_transect_id integer, p_charts text[])
RETURNS TABLE(chart text,key text,name text,size_class text,unit text,total double precision,
 mean double precision,value double precision,sd double precision,se double precision,n integer,
 taxon_id integer,taxon_group text)
LANGUAGE plpgsql STABLE AS $function$
BEGIN
 IF p_charts && ARRAY['substrate','live_coral'] THEN
  RETURN QUERY WITH points AS MATERIALIZED (
   SELECT o.segment,CASE WHEN o.substrate_code IN ('HC-a','HC-b','HC-c') THEN 'HC' WHEN o.substrate_code LIKE 'SI(%' THEN 'SI' ELSE o.substrate_code END code
   FROM substrate_point o WHERE o.transect_id=p_transect_id AND o.substrate_layer='surface'
  ), categories AS (
   SELECT s.code,s.name_zh FROM substrate_type s WHERE s.code IN ('HC','SC','RKC','NIA','SP','RC','RB','SD','SI','OT') AND 'substrate'=ANY(p_charts)
   UNION ALL SELECT 'live_coral','活珊瑚覆蓋率' WHERE 'live_coral'=ANY(p_charts)
  ), segments AS (
   SELECT p.segment,count(*) FILTER(WHERE p.code<>'NA') valid FROM points p GROUP BY p.segment
  ), samples AS (
   SELECT s.segment,c.code,c.name_zh,s.valid,
    count(p.code) FILTER(WHERE p.code=c.code OR (c.code='live_coral' AND p.code IN ('HC','SC'))) hits
   FROM segments s CROSS JOIN categories c LEFT JOIN points p ON p.segment=s.segment GROUP BY s.segment,c.code,c.name_zh,s.valid
  ), totals AS (
   SELECT s.code,s.name_zh,sum(s.hits) FILTER(WHERE s.valid>0) total,
    100.0*sum(s.hits)/NULLIF(sum(s.valid),0) value,
    100.0*sum(s.hits)/NULLIF(sum(s.valid),0) mean,stddev_samp(100.0*s.hits/NULLIF(s.valid,0)) sd,
    count(*) FILTER(WHERE s.valid>0)::int n FROM samples s GROUP BY s.code,s.name_zh
  ) SELECT CASE WHEN t.code='live_coral' THEN 'live_coral' ELSE 'substrate' END,t.code,t.name_zh,NULL::text,'percent',
    t.total::float8,t.mean::float8,t.value::float8,t.sd::float8,(t.sd/sqrt(NULLIF(t.n,0)))::float8,t.n,NULL::int,''::text FROM totals t;
 END IF;
 IF 'taxa'=ANY(p_charts) THEN
  RETURN QUERY WITH samples AS (
   SELECT o.taxon_id,CASE WHEN o.record_status='recorded' THEN o.count END value FROM belt_observation o WHERE o.transect_id=p_transect_id
  ), totals AS (
   SELECT s.taxon_id,sum(s.value)::float8 total,avg(s.value)::float8 mean,stddev_samp(s.value)::float8 sd,count(s.value)::int n FROM samples s GROUP BY s.taxon_id
  ) SELECT 'taxa',x.id::text,x.name_zh,NULLIF(x.size_class,''),
   'individuals_per_100m2'::text,
   t.total,t.mean,t.mean,t.sd,t.sd/sqrt(NULLIF(t.n,0)),t.n,x.id,x.taxon_group::text FROM totals t JOIN taxon x ON x.id=t.taxon_id;
 END IF;
 IF 'impact'=ANY(p_charts) THEN
  RETURN QUERY WITH samples AS (
   SELECT o.impact_type_id,x.name_zh,o.source_unit,
    CASE WHEN o.source_unit='percent' THEN 'percent' WHEN o.source_unit='level' THEN 'historical_level'
     WHEN o.source_unit='count' OR x.has_raw_count OR x.value_type='count' THEN 'count' WHEN x.value_type='percent' THEN 'percent' ELSE 'historical_level' END unit,
    CASE WHEN o.record_status='recorded' THEN o.raw_value END raw,
    o.derived_level,
    (o.source_unit IN ('count','level') OR (o.source_unit IS NULL AND x.has_raw_count)) include_level
   FROM impact_observation_with_level o JOIN impact_type x ON x.id=o.impact_type_id WHERE o.transect_id=p_transect_id
  ), totals AS (
   SELECT s.impact_type_id::text key,s.name_zh,s.unit,sum(s.raw)::float8 total,avg(s.raw)::float8 mean,stddev_samp(s.raw)::float8 sd,count(s.raw)::int n
   FROM samples s GROUP BY s.impact_type_id,s.name_zh,s.unit
   UNION ALL SELECT s.impact_type_id::text||':level',s.name_zh||'（分級）',CASE WHEN s.source_unit='level' THEN 'historical_level' ELSE 'derived_level' END,
    NULL::float8,avg(s.derived_level)::float8,stddev_samp(s.derived_level)::float8,count(s.derived_level)::int
   FROM samples s WHERE s.include_level GROUP BY s.impact_type_id,s.name_zh,CASE WHEN s.source_unit='level' THEN 'historical_level' ELSE 'derived_level' END
  ) SELECT 'impact',t.key,t.name_zh,NULL::text,t.unit,t.total,t.mean,t.mean,t.sd,t.sd/sqrt(NULLIF(t.n,0)),t.n,NULL::int,''::text FROM totals t;
 END IF;
 IF 'bleaching'=ANY(p_charts) THEN
  RETURN QUERY WITH samples AS (
   SELECT c.code,CASE WHEN c.code='HC' AND b.hc_record_status='recorded' THEN b.hc_bleached_count
    WHEN c.code='SC' AND b.sc_record_status='recorded' THEN b.sc_bleached_count END value
   FROM substrate_bleaching b CROSS JOIN (VALUES('HC'),('SC')) c(code) WHERE b.transect_id=p_transect_id
  ), totals AS (
   SELECT s.code,sum(s.value)::float8 total,avg(s.value)::float8 mean,stddev_samp(s.value)::float8 sd,count(s.value)::int n FROM samples s GROUP BY s.code
  ) SELECT 'bleaching',t.code,x.name_zh,NULL::text,'bleached_points',t.total,t.mean,t.mean,t.sd,t.sd/sqrt(NULLIF(t.n,0)),t.n,NULL::int,''::text FROM totals t JOIN substrate_type x ON x.code=t.code;
 END IF;
END $function$;


-- Rare observations are measured on the same four standard belt segments.
INSERT INTO reef_chart_definition VALUES('rare_history','罕見生物','history','individuals_per_100m2','line',10) ON CONFLICT DO NOTHING;
INSERT INTO reef_chart_indicator(chart_key,key,name,sort_order,source,codes)
SELECT 'rare_history',id::text,name_zh,sort_order,'taxa','{}' FROM taxon
WHERE taxon_group='rare' AND NOT is_aggregate AND lower(name_en) IN ('sharks','turtles','mantas');
INSERT INTO reef_chart_taxon_member(chart_key,key,variant,taxon_id)
SELECT 'rare_history',id::text,0,id FROM taxon WHERE taxon_group='rare' AND NOT is_aggregate AND lower(name_en) IN ('sharks','turtles','mantas');

-- Scoped segment samples: aggregate size classes before computing SD/SE.
-- Missing members/NA are not zeros. Select one source representation per taxon.
CREATE OR REPLACE FUNCTION reef_location_chart_samples(p_transect integer,p_charts text[])
RETURNS TABLE(chart_key text,key text,segment integer,value double precision)
LANGUAGE sql STABLE AS $samples$
WITH t AS MATERIALIZED (SELECT * FROM transect WHERE id=p_transect),
indicators AS MATERIALIZED (
 SELECT i.* FROM reef_chart_indicator i JOIN reef_chart_definition c USING(chart_key),t
 WHERE c.chart_key=ANY(p_charts) AND (
 (t.method='line' AND i.source IN ('substrate','morphology')) OR
 (t.method='belt_fish' AND c.chart_key IN ('fish_density','grouper_size','fish_size')) OR
 (t.method='belt_invert' AND c.chart_key IN ('invert_density','clam_size','impact_level','rare_history')))
), points AS MATERIALIZED (
 SELECT p.segment,CASE WHEN p.substrate_code LIKE 'SI(%' THEN 'SI' ELSE p.substrate_code END substrate_code FROM substrate_point p WHERE p.transect_id=p_transect AND p.substrate_layer='surface'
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

CREATE FUNCTION reef_public_event_id(code text, day date, tm text, depth numeric) RETURNS text
LANGUAGE plpgsql IMMUTABLE AS $$
BEGIN
 IF code IS NULL OR btrim(code)='' THEN RAISE EXCEPTION 'Missing siteCode for public event ID' USING ERRCODE='22023'; END IF;
 RETURN 'RC_'||to_char(day,'YYYYMMDD')||'_'||code||'_'||CASE WHEN tm IS NULL OR tm IN ('','na') THEN 'na' ELSE replace(replace(tm,':',''),'-','') END||'_'||trim_scale(depth)::text;
END $$;

ALTER TABLE site_chart_setting DROP CONSTRAINT site_chart_setting_chart_key_check;
ALTER TABLE site_chart_setting ADD CONSTRAINT site_chart_setting_chart_key_check CHECK(chart_key IN
('substrate_depth','taxa_density','rare_history','live_coral_history','impact_history','bleaching_history',
'substrate_cover','fish_density','grouper_size','invert_density','clam_size','impact_level','coral_morphology','fish_size','algae_history'));
-- Explicit legacy mapping. Keep the old rows for old clients; never reset a
-- published/draft visibility override while introducing the new chart keys.
INSERT INTO site_chart_setting(site_id,chart_key,is_visible,sort_order,year_from,year_to,default_depth_m,category_keys,taxon_ids,publication_status,updated_by)
SELECT s.site_id,m.new_key,s.is_visible,s.sort_order,s.year_from,s.year_to,s.default_depth_m,
CASE WHEN m.old_key='substrate_depth' THEN s.category_keys END,s.taxon_ids,s.publication_status,s.updated_by
FROM site_chart_setting s JOIN (VALUES
 ('substrate_depth','substrate_cover'),('substrate_depth','coral_morphology'),('substrate_depth','algae_history'),
 ('taxa_density','fish_density'),('taxa_density','grouper_size'),('taxa_density','invert_density'),('taxa_density','clam_size'),('taxa_density','fish_size'),('impact_history','impact_level')
) m(old_key,new_key) ON s.chart_key=m.old_key WHERE s.publication_status IN ('draft','published')
ON CONFLICT DO NOTHING;

CREATE FUNCTION reef_annotation_scope(d jsonb, legacy_site integer) RETURNS jsonb LANGUAGE sql STABLE AS $$
WITH affected AS (
 SELECT DISTINCT s.id,s.name_zh FROM site s WHERE s.id=legacy_site OR d->'site_ids' @> to_jsonb(ARRAY[s.id])
 OR EXISTS(SELECT 1 FROM reef_location_site m WHERE m.site_id=s.id AND d->'location_ids' @> to_jsonb(ARRAY[m.location_id]))
), places AS (
 SELECT DISTINCT l.id,l.name FROM reef_location l WHERE d->'location_ids' @> to_jsonb(ARRAY[l.id])
 OR EXISTS(SELECT 1 FROM reef_location_site m JOIN affected a ON a.id=m.site_id WHERE m.location_id=l.id)
)
SELECT d||jsonb_build_object('affected_sites',COALESCE((SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM affected a),'[]'::jsonb),
 'affected_locations',COALESCE((SELECT jsonb_agg(to_jsonb(l) ORDER BY id) FROM places l),'[]'::jsonb));
$$;
