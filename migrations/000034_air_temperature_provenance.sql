-- Keep air temperature provenance separate from historical sea/water values.
ALTER TABLE site
 ADD COLUMN cwa_air_station_source text NOT NULL DEFAULT 'unknown' CHECK (cwa_air_station_source IN ('unknown','imported','manual')),
 ADD COLUMN cwa_air_station_updated_at timestamptz,
 ADD COLUMN cwa_air_station_updated_by uuid REFERENCES users(id);
-- Existing mappings have no recorded editor/timestamp; retain unknown provenance.

CREATE TABLE reef_air_reference (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 site_id integer NOT NULL REFERENCES site(id),
 survey_date date NOT NULL,
 event_time text NOT NULL,
 station_id text NOT NULL REFERENCES cwa_air_station(id),
 station_name text NOT NULL,
 air_temperature_c double precision NOT NULL CHECK(air_temperature_c BETWEEN -20 AND 60),
 observed_at timestamptz NOT NULL,
 fetched_at timestamptz NOT NULL,
 UNIQUE(site_id,survey_date,event_time,station_id,station_name,air_temperature_c,observed_at,fetched_at)
);
ALTER TABLE reef_check_entry_metadata
 ADD COLUMN air_temperature_source text NOT NULL DEFAULT 'unknown' CHECK(air_temperature_source IN ('unknown','manual','cwa_codis')),
 ADD COLUMN air_temperature_reference jsonb;
-- Existing values have no trustworthy source; no backfill from today's station mapping.

ALTER FUNCTION reef_submission_from_event(integer) RENAME TO reef_submission_from_event_without_air_source;
CREATE FUNCTION reef_submission_from_event(target integer) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT jsonb_set(reef_submission_from_event_without_air_source(target),'{entry_metadata}',
 COALESCE(reef_submission_from_event_without_air_source(target)->'entry_metadata','{}'::jsonb) ||
 COALESCE((SELECT jsonb_build_object('air_temperature_source',m.air_temperature_source,'air_temperature_reference',m.air_temperature_reference)
 FROM reef_check_entry_metadata m WHERE m.event_id=target),jsonb_build_object('air_temperature_source','unknown','air_temperature_reference',NULL)))
$$;
