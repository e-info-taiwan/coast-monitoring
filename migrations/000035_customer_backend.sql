-- Keep historical identities and observations. Approval/merge of the 57-site
-- master list is a separate, reviewed data operation (D01).
CREATE TABLE reef_location_site (
 location_id integer NOT NULL REFERENCES reef_location(id),
 site_id integer NOT NULL REFERENCES site(id) ON DELETE CASCADE,
 PRIMARY KEY(location_id,site_id)
);
CREATE INDEX reef_location_site_member ON reef_location_site(site_id);
INSERT INTO reef_location_site SELECT reef_location_id,id FROM site WHERE reef_location_id IS NOT NULL;
CREATE FUNCTION reef_legacy_location_sync() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND OLD.reef_location_id IS NOT DISTINCT FROM NEW.reef_location_id THEN RETURN NEW; END IF;
 IF TG_OP='UPDATE' THEN DELETE FROM reef_location_site WHERE site_id=NEW.id AND location_id=OLD.reef_location_id; END IF;
 IF NEW.reef_location_id IS NOT NULL THEN INSERT INTO reef_location_site VALUES(NEW.reef_location_id,NEW.id) ON CONFLICT DO NOTHING; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER reef_legacy_location_sync AFTER INSERT OR UPDATE OF reef_location_id ON site FOR EACH ROW EXECUTE FUNCTION reef_legacy_location_sync();
-- Only already unambiguous members of 花東 acquire their singleton group.
INSERT INTO reef_location(name) VALUES('石梯坪'),('基翬'),('杉原'),('加母子灣') ON CONFLICT DO NOTHING;
INSERT INTO reef_location_site(location_id,site_id)
SELECT own.id,s.id FROM site s JOIN reef_location own ON own.name=s.name_zh
WHERE s.name_zh IN ('石梯坪','基翬','杉原','加母子灣')
 AND (SELECT count(*) FROM site x WHERE x.name_zh=s.name_zh)=1
 AND EXISTS(SELECT 1 FROM reef_location_site m JOIN reef_location l ON l.id=m.location_id WHERE m.site_id=s.id AND l.name='花東')
ON CONFLICT DO NOTHING;
ALTER TABLE site ADD COLUMN historical_aliases text[] NOT NULL DEFAULT '{}';
ALTER TABLE site ADD COLUMN site_defaults jsonb NOT NULL DEFAULT '{}';
ALTER TABLE site ADD COLUMN is_approved boolean NOT NULL DEFAULT false;
-- Explicitly retain the previous public roster until D01 supplies approved IDs.
UPDATE site SET is_approved=is_active;
ALTER TABLE event ADD COLUMN site_snapshot jsonb;
ALTER TABLE event ADD COLUMN end_time text;
ALTER TABLE event ADD COLUMN destructive_storm boolean;
ALTER TABLE event ADD COLUMN last_storm text;
ALTER TABLE substrate_point ADD COLUMN disease_status boolean;
UPDATE public_content SET data=data||jsonb_build_object('fundraising_registration','2027年公益勸募字號｜衛部救字第1151364834號'),updated_at=clock_timestamp()
WHERE kind='settings' AND NOT data ? 'fundraising_registration';
UPDATE public_content SET data=data||jsonb_build_object('end_date',data->>'date','event_type',CASE data->>'event_type' WHEN 'typhoon' THEN 'typhoon' WHEN 'heat_bleaching' THEN 'heat_bleaching' WHEN 'cold' THEN 'cold' ELSE 'unconfirmed_bleaching' END,'site_ids',jsonb_build_array(site_id))
WHERE kind='annotation' AND site_id IS NOT NULL AND NOT data ? 'end_date';
ALTER FUNCTION reef_submission_from_event(integer) RENAME TO reef_submission_before_customer_spec;
CREATE FUNCTION reef_submission_from_event(target integer) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT jsonb_set(jsonb_set(reef_submission_before_customer_spec(target),'{entry_metadata}',
 COALESCE(reef_submission_before_customer_spec(target)->'entry_metadata','{}'::jsonb)||
 (SELECT jsonb_build_object('end_time',end_time,'destructive_storm',destructive_storm,'last_storm',last_storm,'site_snapshot',site_snapshot) FROM event WHERE id=target)),
 '{substrate_points}',COALESCE((SELECT jsonb_agg(p||jsonb_build_object('disease_status',x.disease_status)) FROM
 jsonb_array_elements(reef_submission_before_customer_spec(target)->'substrate_points') p
 JOIN event e ON e.id=target JOIN transect t ON t.event_id=e.event_id AND t.method::text=p->>'transect_key'
 JOIN substrate_point x ON x.transect_id=t.id AND x.position_m=(p->>'position_m')::numeric AND x.substrate_layer::text=p->>'substrate_layer'),'[]'::jsonb))
$$;

INSERT INTO substrate_type(code,numeric_code,name_zh,name_en,sort_order)
VALUES('SI(HC-a)',91,'泥沙（空隙型硬珊瑚）','silt/clay over HC-a',101),('SI(HC-b)',91,'泥沙（葉片型硬珊瑚）','silt/clay over HC-b',102),('SI(HC-c)',91,'泥沙（堅實型硬珊瑚）','silt/clay over HC-c',103)
ON CONFLICT DO NOTHING;

CREATE OR REPLACE FUNCTION reef_event_completeness(target text) RETURNS text[] LANGUAGE sql STABLE AS $$
WITH t AS (
 SELECT t.*,COALESCE(e.submission_snapshot->>'bleaching_mode','')='point_marks'
 AND e.submission_snapshot->>'format' IN ('reefcheck-web-v4','reefcheck-web-v5') AS point_mode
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

UPDATE event e SET site_snapshot=jsonb_strip_nulls(jsonb_build_object(
 'orientation',d.orientation,'distance_shore_m',d.dist_from_shore_m,'distance_river_km',d.dist_from_river_km,
 'river_mouth_width',d.river_mouth_width_m::text,'population_distance_km',d.dist_to_pop_center_km,
 'population_thousands',d.population_size_k,'best_reef',d.is_best_reef,'site_choice_other',d.why_selected,
 'shelter',d.sheltered,'human_impact',d.anthropogenic_impact,'silt',d.siltation,'dynamite_fishing',d.blast_fishing,
 'poison_fishing',d.poison_fishing,'aquarium_fishing',d.aquarium_fishing,'food_invertebrate_collection',d.harvest_inverts_food,
 'souvenir_invertebrate_collection',d.harvest_inverts_curio,'tourism',d.tourist_diving,'sewage',d.sewage_pollution,
 'industrial_pollution',d.industrial_pollution,'commercial_fishing',d.commercial_fishing,'live_fish_trade',d.live_food_fish_trade,
 'recreational_fishing',d.artisinal_recreational,'yachts',d.yachts_present,'other_impact',d.other_impacts,
 'protected',CASE lower(d.any_protection) WHEN 'yes' THEN true WHEN 'no' THEN false END,
 'protection_enforced',CASE lower(d.protection_enforced) WHEN 'yes' THEN true WHEN 'no' THEN false END,
 'poaching',d.poaching_level,'prohibited_other',d.banned_activities,'sponsors',d.affiliations)),
 destructive_storm=CASE lower(d.major_storms) WHEN 'yes' THEN true WHEN 'no' THEN false END,last_storm=d.last_storm
 FROM site_description d WHERE d.survey_id=e.survey_id AND e.site_snapshot IS NULL;
