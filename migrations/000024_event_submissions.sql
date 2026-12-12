-- Historical events remain explicitly unreviewed; never fabricate approvals.
ALTER TABLE event ADD COLUMN review_status text NOT NULL DEFAULT 'pending'
 CHECK(review_status IN ('pending','merged','confirmed'));
ALTER TABLE event ADD COLUMN merged_by uuid REFERENCES users(id);
ALTER TABLE event ADD COLUMN merged_at timestamptz;
ALTER TABLE event ADD COLUMN confirmed_by uuid REFERENCES users(id);
ALTER TABLE event ADD COLUMN confirmed_at timestamptz;
ALTER TABLE event ADD CONSTRAINT event_review_actors CHECK (
 (review_status='pending' AND merged_by IS NULL AND confirmed_by IS NULL AND merged_at IS NULL AND confirmed_at IS NULL) OR
 (review_status='merged' AND merged_by IS NOT NULL AND merged_at IS NOT NULL AND confirmed_by IS NULL AND confirmed_at IS NULL) OR
 (review_status='confirmed' AND merged_by IS NOT NULL AND merged_at IS NOT NULL AND confirmed_by IS NOT NULL AND confirmed_at IS NOT NULL AND merged_by<>confirmed_by));
CREATE TABLE event_submission (
 id bigserial PRIMARY KEY,
 event_id integer NOT NULL REFERENCES event(id) ON DELETE CASCADE,
 submitted_by uuid REFERENCES users(id),
 recorder_names text[] NOT NULL DEFAULT '{}',
 payload jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX event_submission_event ON event_submission(event_id,id);
CREATE TABLE event_merge_audit (
 id bigserial PRIMARY KEY,
 event_id integer NOT NULL REFERENCES event(id) ON DELETE CASCADE,
 actor_id uuid NOT NULL REFERENCES users(id),
 action text NOT NULL CHECK(action IN ('merge','confirm')),
 submission_ids bigint[] NOT NULL,
 resolutions jsonb NOT NULL DEFAULT '{}',
 result jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
-- Changes to official observations revoke both review and publication.
CREATE FUNCTION reef_review_invalidate() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.submission_snapshot IS DISTINCT FROM OLD.submission_snapshot OR
    NEW.missing_reason IS DISTINCT FROM OLD.missing_reason OR
    NEW.survey_id IS DISTINCT FROM OLD.survey_id OR NEW.survey_date IS DISTINCT FROM OLD.survey_date OR
    NEW.event_time IS DISTINCT FROM OLD.event_time OR NEW.depth_m IS DISTINCT FROM OLD.depth_m OR
    NEW.cwa_station_id IS DISTINCT FROM OLD.cwa_station_id OR NEW.activity_id IS DISTINCT FROM OLD.activity_id OR
    NEW.sea_temp_c IS DISTINCT FROM OLD.sea_temp_c OR
    (NEW.updated_at IS DISTINCT FROM OLD.updated_at AND NEW.review_status=OLD.review_status AND NEW.publication_status=OLD.publication_status) THEN
  NEW.review_status='pending'; NEW.merged_by=NULL; NEW.merged_at=NULL;
  NEW.confirmed_by=NULL; NEW.confirmed_at=NULL; NEW.publication_status='draft';
 END IF;
 RETURN NEW;
END $$;
-- Runs before reef_event_modified, so approval-only writes are not invalidated.
CREATE TRIGGER aaa_reef_review_invalidate BEFORE UPDATE ON event FOR EACH ROW EXECUTE FUNCTION reef_review_invalidate();

CREATE TRIGGER participant_review_touch AFTER INSERT OR UPDATE OR DELETE ON transect_participant FOR EACH ROW EXECUTE FUNCTION touch_reef_event();
CREATE FUNCTION reef_metadata_review_touch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN UPDATE event SET updated_at=clock_timestamp() WHERE id=OLD.event_id; END IF;
 IF TG_OP<>'DELETE' THEN UPDATE event SET updated_at=clock_timestamp() WHERE id=NEW.event_id; END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER metadata_review_touch AFTER INSERT OR UPDATE OR DELETE ON reef_check_entry_metadata FOR EACH ROW EXECUTE FUNCTION reef_metadata_review_touch();
