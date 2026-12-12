-- Submitted generations are independent from the currently public observation rows.
ALTER TABLE event ADD COLUMN submission_generation integer NOT NULL DEFAULT 1;
ALTER TABLE event ADD COLUMN review_version bigint NOT NULL DEFAULT 1;
ALTER TABLE event_submission ADD COLUMN generation integer NOT NULL DEFAULT 1;
ALTER TABLE event_submission ADD COLUMN source_kind text NOT NULL DEFAULT 'diver';
ALTER TABLE event_submission ADD COLUMN migration_key text UNIQUE;
ALTER TABLE event_submission ADD COLUMN source_snapshot jsonb;
ALTER TABLE event_submission ADD COLUMN updated_at timestamptz NOT NULL DEFAULT clock_timestamp();
ALTER TABLE event_submission ADD COLUMN supersedes_id bigint UNIQUE REFERENCES event_submission(id);
CREATE INDEX event_submission_generation ON event_submission(event_id,generation,id);
CREATE TABLE event_working_result (
 event_id integer PRIMARY KEY REFERENCES event(id) ON DELETE CASCADE,
 generation integer NOT NULL,
 payload jsonb NOT NULL,
 base_updated_at timestamptz NOT NULL,
 submission_ids bigint[] NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
-- Read the owning rows, not a potentially stale last-submission snapshot.
CREATE FUNCTION reef_submission_from_event(target integer) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT jsonb_build_object(
 'format',CASE WHEN e.submission_snapshot->>'format'='reefcheck-web-v4' THEN 'reefcheck-web-v4' ELSE 'reefcheck-review-v1' END,
 'bleaching_mode',COALESCE(e.submission_snapshot->>'bleaching_mode',''),
 'missing_reason',e.missing_reason,
 'rkc_bleaching_note',COALESCE((SELECT string_agg(DISTINCT NULLIF(t.rkc_bleaching_note,''),'；') FROM transect t WHERE t.event_id=e.event_id),''),
 'other_damage_note',COALESCE((SELECT string_agg(DISTINCT NULLIF(t.other_damage_note,''),'；') FROM transect t WHERE t.event_id=e.event_id),''),
 'event',jsonb_build_object('site_id',s.site_id,'site_name_zh',p.name_zh,'site_name_en__lookup',COALESCE(p.name_en,''),'survey_date',e.survey_date,'event_time',replace(e.event_time,'-',':'),'depth_m',e.depth_m,'cwa_station_id',e.cwa_station_id),
 'entry_metadata',COALESCE((SELECT jsonb_build_object('weather',COALESCE(m.weather,''),'air_temperature_c',m.air_temperature_c,'latitude',m.latitude,'longitude',m.longitude) FROM reef_check_entry_metadata m WHERE m.event_id=e.id), '{}'::jsonb),
 'transects',COALESCE((SELECT jsonb_agg(jsonb_build_object(
  'transect_key',t.method,'method',t.method,'start_time',COALESCE(t.start_time,''),'water_temp_c',t.water_temp_c,
  'rkc_bleaching_note',COALESCE(t.rkc_bleaching_note,''),'other_damage_note',COALESCE(t.other_damage_note,''),'visibility_min_m',t.visibility_min_m,'visibility_max_m',t.visibility_max_m,'comments',COALESCE(t.comments,''),
  'fish_size_mode',COALESCE(t.fish_size_mode,''),'fish_length_mode',COALESCE(t.fish_size_mode,''),'classify_hard_coral',t.classify_hard_coral,'coral_morphology',COALESCE(t.coral_morphology,''),
  'recorders',COALESCE((SELECT jsonb_agg(DISTINCT COALESCE(NULLIF(d.name_zh,''),NULLIF(d.name_en,''),'潛水員 #'||d.id)) FROM transect_participant tp JOIN diver d ON d.id=tp.diver_id WHERE tp.transect_id=t.id AND tp.role='member'),'[]'::jsonb),
  'team_leader',COALESCE((SELECT string_agg(DISTINCT COALESCE(NULLIF(d.name_zh,''),d.name_en),'、') FROM transect_participant tp JOIN diver d ON d.id=tp.diver_id WHERE tp.transect_id=t.id AND tp.role='team_leader'),''),
  'team_scientist',COALESCE((SELECT string_agg(DISTINCT COALESCE(NULLIF(d.name_zh,''),d.name_en),'、') FROM transect_participant tp JOIN diver d ON d.id=tp.diver_id WHERE tp.transect_id=t.id AND tp.role='team_scientist'),'')
 ) ORDER BY t.method) FROM transect t WHERE t.event_id=e.event_id),'[]'::jsonb),
 'substrate_points',COALESCE((SELECT jsonb_agg(jsonb_build_object('transect_key',t.method,'segment',x.segment,'position_m',x.position_m,'substrate_code',x.substrate_code,'substrate_layer',x.substrate_layer,'is_bleached',x.is_bleached,'health_status',x.health_status,'raw_input_code',x.raw_input_code) ORDER BY t.method,x.segment,x.position_m,x.substrate_layer) FROM transect t JOIN substrate_point x ON x.transect_id=t.id WHERE t.event_id=e.event_id),'[]'::jsonb),
 'substrate_bleaching',COALESCE((SELECT jsonb_agg(jsonb_build_object('transect_key',t.method,'segment',x.segment,'substrate_code',v.code,'bleached_points',v.n,'record_status',v.status) ORDER BY x.segment,v.code) FROM transect t JOIN substrate_bleaching x ON x.transect_id=t.id CROSS JOIN LATERAL (VALUES('HC',x.hc_bleached_count,x.hc_record_status),('SC',x.sc_bleached_count,x.sc_record_status)) v(code,n,status) WHERE t.event_id=e.event_id),'[]'::jsonb),
 'belt_observations',COALESCE((SELECT jsonb_agg(jsonb_build_object('transect_key',t.method,'taxon_group',x.taxon_group,'taxon_name_en__lookup',COALESCE(x.name_en,''),'taxon_size_class__lookup',COALESCE(x.size_class,''),'segment',b.segment,'count',b.count,'record_status',b.record_status,'observed_size',COALESCE(b.observed_size,''),'notes',COALESCE(b.notes,'')) ORDER BY t.method,x.id,b.segment) FROM transect t JOIN belt_observation b ON b.transect_id=t.id JOIN taxon x ON x.id=b.taxon_id WHERE t.event_id=e.event_id),'[]'::jsonb),
 'impact_observations',COALESCE((SELECT jsonb_agg(jsonb_build_object('transect_key',t.method,'impact_group',x.impact_group,'impact_name_en__lookup',COALESCE(x.name_en,''),'impact_value_type',CASE WHEN x.has_raw_count THEN 'count' ELSE x.value_type::text END,'segment',b.segment,'raw_value',b.raw_value,'record_status',b.record_status,'source_unit',b.source_unit) ORDER BY x.id,b.segment) FROM transect t JOIN impact_observation b ON b.transect_id=t.id JOIN impact_type x ON x.id=b.impact_type_id WHERE t.event_id=e.event_id),'[]'::jsonb),
 'mud_audit',COALESCE(e.submission_snapshot->'mud_audit','[]'::jsonb)
 ) FROM event e JOIN survey s ON s.id=e.survey_id JOIN site p ON p.id=s.site_id WHERE e.id=target;
$$;
CREATE FUNCTION reef_submission_source_snapshot(target integer) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT jsonb_build_object('event',to_jsonb(e)-'submission_snapshot','survey',to_jsonb(s),'original_submission',e.submission_snapshot-'activity_code',
 'metadata',(SELECT to_jsonb(m) FROM reef_check_entry_metadata m WHERE m.event_id=e.id),
 'transects',COALESCE((SELECT jsonb_agg(to_jsonb(t)||jsonb_build_object(
 'participants',(SELECT jsonb_agg(to_jsonb(x)) FROM transect_participant x WHERE x.transect_id=t.id),
 'points',(SELECT jsonb_agg(to_jsonb(x)) FROM substrate_point x WHERE x.transect_id=t.id),
 'bleaching',(SELECT jsonb_agg(to_jsonb(x)) FROM substrate_bleaching x WHERE x.transect_id=t.id),
 'belt',(SELECT jsonb_agg(to_jsonb(x)) FROM belt_observation x WHERE x.transect_id=t.id),
 'impacts',(SELECT jsonb_agg(to_jsonb(x)) FROM impact_observation x WHERE x.transect_id=t.id),'incidental_sightings',(SELECT jsonb_agg(to_jsonb(x)) FROM incidental_sighting x WHERE x.transect_id=t.id)) ORDER BY t.id) FROM transect t WHERE t.event_id=e.event_id),'[]'::jsonb))
 FROM event e JOIN survey s ON s.id=e.survey_id WHERE e.id=target;
$$;
-- One preserved source per existing draft. Unknown authors remain NULL. Original rows stay intact.
INSERT INTO event_submission(event_id,generation,source_kind,migration_key,payload,source_snapshot,recorder_names)
 SELECT e.id,e.submission_generation,'migrated_draft','legacy-draft:'||e.id,reef_submission_from_event(e.id),reef_submission_source_snapshot(e.id),
 COALESCE((SELECT array_agg(DISTINCT COALESCE(NULLIF(d.name_zh,''),NULLIF(d.name_en,''),'潛水員 #'||d.id)) FROM transect t JOIN transect_participant tp ON tp.transect_id=t.id JOIN diver d ON d.id=tp.diver_id WHERE t.event_id=e.event_id),'{}'::text[])
 FROM event e WHERE e.publication_status='draft'
 AND (NOT EXISTS(SELECT 1 FROM event_submission x WHERE x.event_id=e.id) OR (e.review_status='pending' AND EXISTS(SELECT 1 FROM transect t WHERE t.event_id=e.event_id)))
 ON CONFLICT(migration_key) DO NOTHING;
-- Preserve active merged results created by the previous release.
INSERT INTO event_working_result(event_id,generation,payload,base_updated_at,submission_ids)
 SELECT e.id,e.submission_generation,a.result,e.updated_at,a.submission_ids FROM event e
 CROSS JOIN LATERAL(SELECT result,submission_ids FROM event_merge_audit WHERE event_id=e.id AND action='merge' ORDER BY id DESC LIMIT 1)a
 WHERE e.publication_status<>'published' AND e.review_status IN ('merged','confirmed') ON CONFLICT DO NOTHING;
-- Already-public sources belong to a completed generation and must not conflict with future edits.
UPDATE event_submission x SET generation=0 WHERE EXISTS(SELECT 1 FROM event e WHERE e.id=x.event_id AND e.publication_status='published');
-- Review-only writes must not change the public data timestamp or withdraw publication.
CREATE OR REPLACE FUNCTION reef_event_modified() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF (to_jsonb(NEW)-ARRAY['review_status','merged_by','merged_at','confirmed_by','confirmed_at','review_version','submission_generation','updated_at']) IS DISTINCT FROM
    (to_jsonb(OLD)-ARRAY['review_status','merged_by','merged_at','confirmed_by','confirmed_at','review_version','submission_generation','updated_at']) OR NEW.updated_at IS DISTINCT FROM OLD.updated_at THEN
  NEW.updated_at=clock_timestamp();
 ELSE NEW.updated_at=OLD.updated_at; END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION reef_review_invalidate() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF current_setting('coast.publish_event',true)=OLD.id::text THEN RETURN NEW; END IF;
 IF (to_jsonb(NEW)-ARRAY['review_status','merged_by','merged_at','confirmed_by','confirmed_at','review_version','submission_generation','updated_at','publication_status']) IS DISTINCT FROM
    (to_jsonb(OLD)-ARRAY['review_status','merged_by','merged_at','confirmed_by','confirmed_at','review_version','submission_generation','updated_at','publication_status']) OR NEW.updated_at IS DISTINCT FROM OLD.updated_at THEN
  NEW.review_status='pending';NEW.merged_by=NULL;NEW.merged_at=NULL;NEW.confirmed_by=NULL;NEW.confirmed_at=NULL;NEW.review_version=OLD.review_version+1;
 END IF;
 RETURN NEW;
END $$;

-- Editing creates a superseding row. Original submitted evidence is never rewritten.
CREATE FUNCTION immutable_event_submission() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 RAISE EXCEPTION 'Submitted records are immutable; create a superseding submission' USING ERRCODE='23514';
END $$;
CREATE TRIGGER event_submission_immutable BEFORE UPDATE ON event_submission FOR EACH ROW EXECUTE FUNCTION immutable_event_submission();

CREATE TRIGGER incidental_review_touch AFTER INSERT OR UPDATE OR DELETE ON incidental_sighting FOR EACH ROW EXECUTE FUNCTION touch_reef_event();
