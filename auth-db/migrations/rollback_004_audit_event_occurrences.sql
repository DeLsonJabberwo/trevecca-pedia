BEGIN;

DROP TRIGGER IF EXISTS trg_notify_auth_audit_occurrence ON audit_event_occurrences;
DROP FUNCTION IF EXISTS notify_auth_audit_occurrence();
DROP TABLE IF EXISTS audit_event_occurrences;

COMMIT;
