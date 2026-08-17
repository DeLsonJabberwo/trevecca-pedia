BEGIN;

DROP TRIGGER IF EXISTS trg_notify_auth_audit_event ON audit_events;
DROP FUNCTION IF EXISTS notify_auth_audit_event();

COMMIT;
