CREATE TABLE reef_event_identity_review (
 event_id integer NOT NULL REFERENCES event(id) ON DELETE CASCADE,
 candidate_event_id integer NOT NULL REFERENCES event(id) ON DELETE CASCADE,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','separate','merged')),
 resolved_by uuid REFERENCES users(id), resolved_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(event_id,candidate_event_id), CHECK(event_id<>candidate_event_id)
);
