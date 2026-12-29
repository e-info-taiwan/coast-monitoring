CREATE TABLE reef_import_site_match (
 id bigserial PRIMARY KEY, source_sha256 text NOT NULL, source_filename text NOT NULL,
 source_row integer NOT NULL, source_identity jsonb NOT NULL, candidates integer[] NOT NULL DEFAULT '{}',
 target_site_id integer REFERENCES site(id), status text NOT NULL CHECK(status IN ('matched','pending','confirmed')),
 reason text NOT NULL DEFAULT '', confirmed_by uuid REFERENCES users(id), confirmed_at timestamptz,
 updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(source_sha256,source_filename,source_row)
);
ALTER TABLE reef_handboard_photo ADD COLUMN original_filename text NOT NULL DEFAULT '';
-- Files remain private. Historical absent originals are reported as missing;
-- regenerated reports are never represented as original Excel files.
CREATE TABLE reef_original_file (
 id bigserial PRIMARY KEY, original_filename text NOT NULL, content_type text NOT NULL,
 source_sha256 text NOT NULL, file_bytes bytea NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 uploaded_by uuid REFERENCES users(id), UNIQUE(source_sha256,original_filename)
);
CREATE TABLE reef_original_file_event (
 file_id bigint REFERENCES reef_original_file(id),event_id integer REFERENCES event(id) ON DELETE CASCADE,
 method text NOT NULL CHECK(method IN ('line','belt_fish','belt_invert')),PRIMARY KEY(file_id,event_id,method)
);
