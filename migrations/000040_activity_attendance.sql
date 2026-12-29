-- Activity attendance is independent of transect recording roles.
CREATE TABLE activity_attendance (
 id bigserial PRIMARY KEY,
 activity_id bigint NOT NULL REFERENCES public_content(id),
 diver_id integer NOT NULL REFERENCES diver(id),
 attendance_date date NOT NULL,
 is_active boolean NOT NULL DEFAULT true,
 evidence text NOT NULL CHECK (length(btrim(evidence))>0),
 created_by uuid NOT NULL REFERENCES users(id),
 updated_by uuid NOT NULL REFERENCES users(id),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(activity_id,diver_id,attendance_date)
);
CREATE INDEX activity_attendance_diver ON activity_attendance(diver_id,attendance_date);
CREATE TABLE activity_attendance_source (
 id bigserial PRIMARY KEY,
 batch text NOT NULL,
 source_key text NOT NULL,
 source_url text NOT NULL,
 source_data jsonb NOT NULL,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','linked','dismissed')),
 attendance_id bigint REFERENCES activity_attendance(id),
 reason text NOT NULL DEFAULT '',
 reviewed_by uuid REFERENCES users(id),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(batch,source_key),
 CHECK((status='linked')=(attendance_id IS NOT NULL))
);
CREATE INDEX activity_attendance_source_status ON activity_attendance_source(status,id);
CREATE TABLE activity_attendance_audit (
 id bigserial PRIMARY KEY,
 attendance_id bigint REFERENCES activity_attendance(id),
 source_id bigint REFERENCES activity_attendance_source(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 action text NOT NULL,
 before_data jsonb,
 after_data jsonb,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE FUNCTION guard_activity_attendance() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM public_content WHERE id=NEW.activity_id AND kind='activity') THEN
  RAISE EXCEPTION 'attendance parent must be a calendar activity' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER activity_attendance_parent BEFORE INSERT OR UPDATE ON activity_attendance
 FOR EACH ROW EXECUTE FUNCTION guard_activity_attendance();
CREATE FUNCTION protect_activity_attendance_source() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.batch IS DISTINCT FROM OLD.batch OR NEW.source_key IS DISTINCT FROM OLD.source_key
 OR NEW.source_url IS DISTINCT FROM OLD.source_url OR NEW.source_data IS DISTINCT FROM OLD.source_data THEN
  RAISE EXCEPTION 'attendance source evidence is immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER activity_attendance_source_immutable BEFORE UPDATE ON activity_attendance_source
 FOR EACH ROW EXECUTE FUNCTION protect_activity_attendance_source();
