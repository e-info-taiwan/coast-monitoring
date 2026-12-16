-- Image bytes are stored durably in PostgreSQL, not the ephemeral Cloud Run disk.
CREATE TABLE reef_handboard_photo (
 id uuid PRIMARY KEY,
 entry_config_id integer NOT NULL REFERENCES reef_check_activity(id),
 site_id integer NOT NULL REFERENCES site(id),
 survey_date date NOT NULL,
 method text NOT NULL CHECK(method IN ('line','belt_fish','belt_invert')),
 content_type text NOT NULL CHECK(content_type IN ('image/jpeg','image/png')),
 image_bytes bytea NOT NULL CHECK(octet_length(image_bytes) BETWEEN 1 AND 5242880),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
ALTER FUNCTION reef_submission_from_event(integer) RENAME TO reef_submission_from_event_without_photos;
CREATE FUNCTION reef_submission_from_event(target integer) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT reef_submission_from_event_without_photos(target) || jsonb_build_object('handboard_photos',COALESCE(e.submission_snapshot->'handboard_photos','[]'::jsonb), 'entry_metadata',jsonb_build_object('weather','','air_temperature_c',NULL,'latitude',NULL,'longitude',NULL) || (reef_submission_from_event_without_photos(target)->'entry_metadata')) FROM event e WHERE e.id=target;
$$;
