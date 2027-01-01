-- A reviewed unknown remains NULL; it is independent of disease and bleaching.
ALTER TABLE substrate_point ADD COLUMN health_reviewed boolean NOT NULL DEFAULT false;
UPDATE substrate_point SET health_reviewed=true WHERE health_status IS NOT NULL;
COMMENT ON COLUMN substrate_point.health_reviewed IS 'Explicit point bleaching review; true with NULL health_status means reviewed but unknown, never not_bleached.';

CREATE OR REPLACE FUNCTION reef_event_completeness(target text) RETURNS text[] LANGUAGE sql STABLE AS $$
WITH t AS (
 SELECT t.*,COALESCE(e.submission_snapshot->>'bleaching_mode','')='point_marks' AS point_mode
 FROM transect t JOIN event e ON e.event_id=t.event_id WHERE t.event_id=target
), issues AS (
 SELECT unnest(reef_event_board_completeness(target)) AS issue
 UNION ALL SELECT '底質白化附表需完整四段，未記錄請標記 NA' FROM t CROSS JOIN generate_series(1,4) seg
 WHERE t.method='line' AND NOT t.point_mode AND NOT EXISTS(SELECT 1 FROM substrate_bleaching b WHERE b.transect_id=t.id AND b.segment=seg)
 UNION ALL SELECT '逐格珊瑚白化尚未完成核對' FROM t JOIN substrate_point p ON p.transect_id=t.id
 WHERE t.point_mode AND p.substrate_layer='surface' AND p.substrate_code IN('HC','HC-a','HC-b','HC-c','SC','SI(HC)','SI(SC)','SI(HC-a)','SI(HC-b)','SI(HC-c)') AND p.health_status IS NULL AND NOT p.health_reviewed AND (t.entry_format='reefcheck-web-v5' OR p.disease_status IS DISTINCT FROM true)
 UNION ALL SELECT '非表面珊瑚點不可標記白化' FROM t JOIN substrate_point p ON p.transect_id=t.id
 WHERE (p.health_status IS NOT NULL OR p.disease_status IS NOT NULL OR p.health_reviewed) AND (p.substrate_layer<>'surface' OR p.substrate_code NOT IN('HC','HC-a','HC-b','HC-c','SC','SI(HC)','SI(SC)','SI(HC-a)','SI(HC-b)','SI(HC-c)'))
 UNION ALL SELECT '白化點數超過對應底質點數' FROM t JOIN substrate_bleaching b ON b.transect_id=t.id
 WHERE (b.hc_record_status='recorded' AND (b.hc_bleached_count<0 OR b.hc_bleached_count>(SELECT count(*) FROM substrate_point p WHERE p.transect_id=t.id AND p.segment=b.segment AND p.substrate_layer='surface' AND p.substrate_code IN('HC','HC-a','HC-b','HC-c'))))
 OR (b.sc_record_status='recorded' AND (b.sc_bleached_count<0 OR b.sc_bleached_count>(SELECT count(*) FROM substrate_point p WHERE p.transect_id=t.id AND p.segment=b.segment AND p.substrate_layer='surface' AND p.substrate_code='SC')))
 UNION ALL SELECT '生物觀測方法或體長模式不符，合計列不可手填' FROM t JOIN belt_observation b ON b.transect_id=t.id JOIN taxon x ON x.id=b.taxon_id
 WHERE x.is_aggregate OR (x.taxon_group='fish' AND t.method<>'belt_fish') OR (x.taxon_group<>'fish' AND t.method<>'belt_invert')
 OR (x.taxon_group='fish' AND lower(x.name_en)='grouper' AND (t.fish_size_mode='combined')<>(COALESCE(x.size_class,'')=''))
 UNION ALL SELECT '環境衝擊調查方法不符' FROM t JOIN impact_observation o ON o.transect_id=t.id WHERE t.method<>'belt_invert'
) SELECT COALESCE(array_agg(DISTINCT issue),'{}'::text[]) FROM issues;
$$;

ALTER FUNCTION reef_submission_from_event(integer) RENAME TO reef_submission_before_health_review;
CREATE FUNCTION reef_submission_from_event(target integer) RETURNS jsonb LANGUAGE sql STABLE AS $$
WITH source AS (SELECT reef_submission_before_health_review(target) AS payload)
SELECT jsonb_set(payload,'{substrate_points}',COALESCE((
 SELECT jsonb_agg(p||jsonb_build_object('health_reviewed',x.health_reviewed) ORDER BY x.segment,x.position_m,x.substrate_layer)
 FROM jsonb_array_elements(payload->'substrate_points') p
 JOIN event e ON e.id=target JOIN transect t ON t.event_id=e.event_id AND t.method::text=p->>'transect_key'
 JOIN substrate_point x ON x.transect_id=t.id AND x.position_m=(p->>'position_m')::numeric AND x.substrate_layer::text=p->>'substrate_layer'
),'[]'::jsonb)) FROM source;
$$;
