-- Add an independent total observation; never derive it from classified rows.
INSERT INTO taxon(taxon_group,name_zh,name_en,size_class,is_aggregate,sort_order)
VALUES('fish','鸚哥魚（不分體長）','Parrotfish',NULL,false,71)
ON CONFLICT(taxon_group,name_en,(COALESCE(size_class,''))) DO NOTHING;
INSERT INTO reef_entry_required_taxon(template_format,taxon_id,row_id)
SELECT 'reefcheck-web-v5',id,'15' FROM taxon
WHERE taxon_group='fish' AND name_en='Parrotfish' AND COALESCE(size_class,'')='' AND NOT is_aggregate;

-- v4/legacy boards keep their original meanings. v5 applies the mode to
-- every species with size rows in the formal board, not just Grouper.
CREATE FUNCTION reef_fish_taxon_matches_mode(target integer, mode text, board text)
RETURNS boolean LANGUAGE sql STABLE AS $$
SELECT CASE WHEN COALESCE(board,'')<>'reefcheck-web-v5' THEN
 (lower(x.name_en)<>'grouper' OR (mode='combined')=(COALESCE(x.size_class,'')=''))
 AND NOT (x.name_en='Parrotfish' AND COALESCE(x.size_class,'')='')
ELSE CASE WHEN mode='combined' THEN COALESCE(x.size_class,'')=''
 WHEN mode='split' THEN COALESCE(x.size_class,'')<>'' OR NOT EXISTS (
 SELECT 1 FROM taxon sized JOIN reef_entry_required_taxon r ON r.taxon_id=sized.id
 WHERE r.template_format=board AND sized.is_active AND NOT sized.is_aggregate
 AND sized.taxon_group=x.taxon_group AND lower(sized.name_en)=lower(x.name_en)
 AND COALESCE(sized.size_class,'')<>'') ELSE false END END
FROM taxon x WHERE x.id=target;
$$;

CREATE OR REPLACE FUNCTION reef_event_board_completeness(target text) RETURNS text[] LANGUAGE sql STABLE AS $$
WITH e AS (SELECT e.*,s.site_id FROM event e JOIN survey s ON s.id=e.survey_id WHERE event_id=target),
t AS (SELECT t.*,COALESCE(t.entry_format,e.submission_snapshot->>'format','') AS template_format FROM transect t JOIN e ON e.event_id=t.event_id),
missing_taxa AS (
 SELECT x.taxon_group::text AS board,x.name_zh,COALESCE(x.size_class,'') AS size_class,seg
 FROM t JOIN taxon x ON x.is_active AND NOT x.is_aggregate CROSS JOIN generate_series(1,4) seg
 WHERE ((t.method='belt_fish' AND x.taxon_group='fish' AND reef_fish_taxon_matches_mode(x.id,t.fish_size_mode,t.template_format))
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

CREATE OR REPLACE FUNCTION reef_event_completeness(target text) RETURNS text[] LANGUAGE sql STABLE AS $$
WITH t AS (
 SELECT t.*,COALESCE(t.entry_format,e.submission_snapshot->>'format','') AS template_format,COALESCE(e.submission_snapshot->>'bleaching_mode','')='point_marks' AS point_mode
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
 OR (x.taxon_group='fish' AND NOT reef_fish_taxon_matches_mode(x.id,t.fish_size_mode,t.template_format))
 UNION ALL SELECT '環境衝擊調查方法不符' FROM t JOIN impact_observation o ON o.transect_id=t.id WHERE t.method<>'belt_invert'
) SELECT COALESCE(array_agg(DISTINCT issue),'{}'::text[]) FROM issues;
$$;

