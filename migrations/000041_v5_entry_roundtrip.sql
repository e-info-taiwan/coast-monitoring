-- Preserve the input board separately for each method when v4 and v5 share a tank.
ALTER TABLE transect ADD COLUMN entry_format text CHECK(entry_format IN ('reefcheck-web-v4','reefcheck-web-v5'));

-- Point mode is explicit and also survives mixed-version reviewed submissions.
CREATE OR REPLACE VIEW substrate_bleaching_summary AS
WITH point_mode AS (
 SELECT t.id FROM transect t JOIN event e ON e.event_id=t.event_id
 WHERE e.submission_snapshot->>'bleaching_mode'='point_marks'
), counts AS (
 SELECT b.transect_id,b.segment,'HC'::text AS code,
 CASE WHEN b.hc_record_status='recorded' THEN b.hc_bleached_count END::numeric AS bleached
 FROM substrate_bleaching b WHERE NOT EXISTS(SELECT 1 FROM point_mode m WHERE m.id=b.transect_id)
 UNION ALL SELECT b.transect_id,b.segment,'SC',CASE WHEN b.sc_record_status='recorded' THEN b.sc_bleached_count END::numeric
 FROM substrate_bleaching b WHERE NOT EXISTS(SELECT 1 FROM point_mode m WHERE m.id=b.transect_id)
 UNION ALL SELECT p.transect_id,p.segment,'HC',p.derived_hc_bleached_point_count::numeric FROM substrate_bleaching_point_summary p JOIN point_mode m ON m.id=p.transect_id
 UNION ALL SELECT p.transect_id,p.segment,'SC',p.derived_sc_bleached_point_count::numeric FROM substrate_bleaching_point_summary p JOIN point_mode m ON m.id=p.transect_id
), segments AS (
 SELECT c.*,s.category_points AS denominator FROM counts c LEFT JOIN substrate_segment_summary s
 ON s.transect_id=c.transect_id AND s.segment=c.segment AND s.code=c.code
)
SELECT transect_id,code,count(bleached)::int AS n,sum(bleached)::bigint AS total,avg(bleached) AS mean,
stddev_samp(bleached) AS sd,stddev_samp(bleached)/sqrt(NULLIF(count(bleached),0)) AS se,
100.0*sum(bleached)/NULLIF(sum(denominator) FILTER (WHERE bleached IS NOT NULL),0) AS bleaching_percent
FROM segments GROUP BY transect_id,code;

CREATE OR REPLACE FUNCTION reef_event_completeness(target text) RETURNS text[] LANGUAGE sql STABLE AS $$
WITH t AS (
 SELECT t.*,COALESCE(e.submission_snapshot->>'bleaching_mode','')='point_marks' AS point_mode
 FROM transect t JOIN event e ON e.event_id=t.event_id WHERE t.event_id=target
), issues AS (
 SELECT unnest(reef_event_board_completeness(target)) AS issue
 UNION ALL SELECT '底質白化附表需完整四段，未記錄請標記 NA' FROM t CROSS JOIN generate_series(1,4) seg
 WHERE t.method='line' AND NOT t.point_mode AND NOT EXISTS(SELECT 1 FROM substrate_bleaching b WHERE b.transect_id=t.id AND b.segment=seg)
 UNION ALL SELECT '逐格珊瑚白化尚未完成核對' FROM t JOIN substrate_point p ON p.transect_id=t.id
 WHERE t.point_mode AND p.substrate_layer='surface' AND p.substrate_code IN('HC','HC-a','HC-b','HC-c','SC','SI(HC)','SI(SC)','SI(HC-a)','SI(HC-b)','SI(HC-c)') AND p.health_status IS NULL AND p.disease_status IS DISTINCT FROM true
 UNION ALL SELECT '非表面珊瑚點不可標記白化' FROM t JOIN substrate_point p ON p.transect_id=t.id
 WHERE (p.health_status IS NOT NULL OR p.disease_status IS NOT NULL) AND (p.substrate_layer<>'surface' OR p.substrate_code NOT IN('HC','HC-a','HC-b','HC-c','SC','SI(HC)','SI(SC)','SI(HC-a)','SI(HC-b)','SI(HC-c)'))
 UNION ALL SELECT '白化點數超過對應底質點數' FROM t JOIN substrate_bleaching b ON b.transect_id=t.id
 WHERE (b.hc_record_status='recorded' AND (b.hc_bleached_count<0 OR b.hc_bleached_count>(SELECT count(*) FROM substrate_point p WHERE p.transect_id=t.id AND p.segment=b.segment AND p.substrate_layer='surface' AND p.substrate_code IN('HC','HC-a','HC-b','HC-c'))))
 OR (b.sc_record_status='recorded' AND (b.sc_bleached_count<0 OR b.sc_bleached_count>(SELECT count(*) FROM substrate_point p WHERE p.transect_id=t.id AND p.segment=b.segment AND p.substrate_layer='surface' AND p.substrate_code='SC')))
 UNION ALL SELECT '生物觀測方法或體長模式不符，合計列不可手填' FROM t JOIN belt_observation b ON b.transect_id=t.id JOIN taxon x ON x.id=b.taxon_id
 WHERE x.is_aggregate OR (x.taxon_group='fish' AND t.method<>'belt_fish') OR (x.taxon_group<>'fish' AND t.method<>'belt_invert')
 OR (x.taxon_group='fish' AND lower(x.name_en)='grouper' AND (t.fish_size_mode='combined')<>(COALESCE(x.size_class,'')=''))
 UNION ALL SELECT '環境衝擊調查方法不符' FROM t JOIN impact_observation o ON o.transect_id=t.id WHERE t.method<>'belt_invert'
) SELECT COALESCE(array_agg(DISTINCT issue),'{}'::text[]) FROM issues;
$$;

-- Preserve v5 format and original point input codes when reopening published data.
ALTER FUNCTION reef_submission_from_event(integer) RENAME TO reef_submission_before_v5_entry;
CREATE FUNCTION reef_submission_from_event(target integer) RETURNS jsonb LANGUAGE sql STABLE AS $$
WITH source AS (SELECT reef_submission_before_v5_entry(target) AS payload),
points AS (
 SELECT COALESCE(jsonb_agg(p||jsonb_build_object('raw_input_code',x.raw_input_code) ORDER BY (p->>'segment')::int,(p->>'position_m')::numeric,p->>'substrate_layer'),'[]'::jsonb) AS data
 FROM source CROSS JOIN LATERAL jsonb_array_elements(payload->'substrate_points') p
 JOIN event e ON e.id=target JOIN transect t ON t.event_id=e.event_id AND t.method::text=p->>'transect_key'
 JOIN substrate_point x ON x.transect_id=t.id AND x.position_m=(p->>'position_m')::numeric AND x.substrate_layer::text=p->>'substrate_layer'
)
SELECT jsonb_set(jsonb_set(jsonb_set(payload,'{transects}',COALESCE((SELECT jsonb_agg(j||jsonb_build_object('entry_format',t.entry_format)) FROM jsonb_array_elements(payload->'transects') j JOIN transect t ON t.event_id=e.event_id AND t.method::text=j->>'method'),'[]'::jsonb)),'{format}',to_jsonb(CASE WHEN e.submission_snapshot->>'format' IN ('reefcheck-web-v4','reefcheck-web-v5') THEN e.submission_snapshot->>'format' ELSE payload->>'format' END)),'{substrate_points}',points.data)
FROM source CROSS JOIN points JOIN event e ON e.id=target;
$$;

CREATE OR REPLACE FUNCTION reef_event_board_completeness(target text) RETURNS text[] LANGUAGE sql STABLE AS $$
WITH e AS (SELECT e.*,s.site_id FROM event e JOIN survey s ON s.id=e.survey_id WHERE event_id=target),
t AS (SELECT t.*,COALESCE(t.entry_format,e.submission_snapshot->>'format','') AS template_format FROM transect t JOIN e ON e.event_id=t.event_id),
missing_taxa AS (
 SELECT x.taxon_group::text AS board,x.name_zh,COALESCE(x.size_class,'') AS size_class,seg
 FROM t JOIN taxon x ON x.is_active AND NOT x.is_aggregate CROSS JOIN generate_series(1,4) seg
 WHERE ((t.method='belt_fish' AND x.taxon_group='fish' AND (lower(x.name_en)<>'grouper' OR (t.fish_size_mode='combined')=(COALESCE(x.size_class,'')='')))
 OR (t.method='belt_invert' AND (x.taxon_group='invert' OR (x.taxon_group='rare' AND lower(COALESCE(x.name_en,''))<>'other'))))
 AND (t.template_format NOT IN ('reefcheck-web-v4','reefcheck-web-v5') OR EXISTS(SELECT 1 FROM reef_entry_required_taxon r WHERE r.template_format=t.template_format AND r.taxon_id=x.id))
 AND NOT EXISTS(SELECT 1 FROM belt_observation b WHERE b.transect_id=t.id AND b.taxon_id=x.id AND b.segment=seg)
), missing_impacts AS (
 SELECT x.name_zh,seg FROM t CROSS JOIN impact_type x CROSS JOIN generate_series(1,4) seg
 WHERE t.method='belt_invert' AND x.is_active
 AND (t.template_format NOT IN ('reefcheck-web-v4','reefcheck-web-v5') OR EXISTS(SELECT 1 FROM reef_entry_required_impact r WHERE r.template_format=t.template_format AND r.impact_type_id=x.id))
 AND NOT EXISTS(SELECT 1 FROM impact_observation o WHERE o.transect_id=t.id AND o.impact_type_id=x.id AND o.segment=seg)
), issues AS (
 SELECT '缺少正式樣點、日期、時間或深度' AS issue FROM e
 WHERE NOT EXISTS(SELECT 1 FROM site WHERE id=e.site_id AND is_active)
 OR (COALESCE(NULLIF(btrim(event_time),''),'na') <> 'na' AND event_time !~ '^([01][0-9]|2[0-3])[:-][0-5][0-9]$') OR depth_m<0
 UNION ALL SELECT '至少需要一個調查方法' WHERE NOT EXISTS(SELECT 1 FROM t)
 UNION ALL SELECT '每個方法需有記錄者' FROM t WHERE NOT EXISTS(SELECT 1 FROM transect_participant p WHERE p.transect_id=t.id)
 UNION ALL SELECT '魚類體長模式未指定' FROM t WHERE method='belt_fish' AND (fish_size_mode IS NULL OR fish_size_mode NOT IN ('split','combined'))
 UNION ALL SELECT '底質需完整 160 點，四段各 40 個指定位置' FROM t
 WHERE method='line' AND (
 EXISTS(SELECT 1 FROM generate_series(1,4) seg CROSS JOIN generate_series(0,39) pos
 WHERE NOT EXISTS(SELECT 1 FROM substrate_point p WHERE p.transect_id=t.id AND p.substrate_layer='surface' AND p.segment=seg AND p.position_m=(seg-1)*25+pos*0.5))
 OR (SELECT count(*) FROM substrate_point p WHERE p.transect_id=t.id AND p.substrate_layer='surface')<>160)
 UNION ALL SELECT format('%s手板缺少「%s%s」：第 %s 段',CASE board WHEN 'fish' THEN '魚類' WHEN 'invert' THEN '無脊椎' ELSE '罕見生物' END,name_zh,CASE WHEN size_class='' THEN '' ELSE ' '||size_class END,string_agg(seg::text,'、' ORDER BY seg))
 FROM missing_taxa GROUP BY board,name_zh,size_class
 UNION ALL SELECT format('環境衝擊手板缺少「%s」：第 %s 段',name_zh,string_agg(seg::text,'、' ORDER BY seg)) FROM missing_impacts GROUP BY name_zh
 UNION ALL SELECT '觀測值或 NA 狀態無效' FROM t WHERE
 EXISTS(SELECT 1 FROM belt_observation b WHERE b.transect_id=t.id AND (b.segment NOT BETWEEN 1 AND 4 OR b.count<0 OR b.record_status NOT IN ('recorded','not_recorded')))
 OR EXISTS(SELECT 1 FROM impact_observation o JOIN impact_type x ON x.id=o.impact_type_id WHERE o.transect_id=t.id AND (o.segment NOT BETWEEN 1 AND 4 OR o.raw_value<0 OR o.record_status NOT IN ('recorded','not_recorded') OR (o.record_status='recorded' AND ((x.value_type='percent' AND o.raw_value>100) OR (x.has_raw_count AND o.raw_value<>trunc(o.raw_value))))))
 UNION ALL SELECT '含 NA 需填未記錄原因' FROM e WHERE trim(COALESCE(missing_reason,''))='' AND EXISTS(SELECT 1 FROM t WHERE
 EXISTS(SELECT 1 FROM substrate_point p WHERE p.transect_id=t.id AND p.substrate_code='NA')
 OR EXISTS(SELECT 1 FROM belt_observation b WHERE b.transect_id=t.id AND b.record_status='not_recorded')
 OR EXISTS(SELECT 1 FROM impact_observation o WHERE o.transect_id=t.id AND o.record_status='not_recorded')
 OR EXISTS(SELECT 1 FROM substrate_bleaching b WHERE b.transect_id=t.id AND (b.hc_record_status='not_recorded' OR b.sc_record_status='not_recorded')))
) SELECT COALESCE(array_agg(DISTINCT issue),'{}'::text[]) FROM issues;
$$;
