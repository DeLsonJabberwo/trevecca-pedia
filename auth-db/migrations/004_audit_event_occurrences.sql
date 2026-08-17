BEGIN;

CREATE TABLE IF NOT EXISTS audit_event_occurrences (
    audit_event_id      UUID PRIMARY KEY REFERENCES audit_events(event_id) ON DELETE RESTRICT,
    occurrence_count    BIGINT NOT NULL DEFAULT 1 CHECK (occurrence_count > 0),
    last_occurred_at    TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

INSERT INTO audit_event_occurrences (audit_event_id, occurrence_count, last_occurred_at)
SELECT event_id, 1, occurred_at
FROM audit_events
WHERE event_type IN ('auth.login.failed', 'auth.registration.denied')
ON CONFLICT (audit_event_id) DO NOTHING;

CREATE INDEX IF NOT EXISTS idx_auth_audit_occurrences_recent
ON audit_event_occurrences (last_occurred_at DESC, audit_event_id);

CREATE OR REPLACE FUNCTION notify_auth_audit_occurrence()
RETURNS TRIGGER AS $$
BEGIN
    PERFORM pg_notify('auth_audit_events', NEW.audit_event_id::text);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_notify_auth_audit_occurrence ON audit_event_occurrences;
CREATE TRIGGER trg_notify_auth_audit_occurrence
AFTER UPDATE ON audit_event_occurrences
FOR EACH ROW EXECUTE FUNCTION notify_auth_audit_occurrence();

COMMIT;
