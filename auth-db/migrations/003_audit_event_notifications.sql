BEGIN;

CREATE OR REPLACE FUNCTION notify_auth_audit_event()
RETURNS TRIGGER AS $$
BEGIN
    PERFORM pg_notify('auth_audit_events', NEW.event_id::text);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_notify_auth_audit_event ON audit_events;
CREATE TRIGGER trg_notify_auth_audit_event
AFTER INSERT ON audit_events
FOR EACH ROW EXECUTE FUNCTION notify_auth_audit_event();

COMMIT;
