-- Rollback: Remove authentication audit events

BEGIN;

DROP TABLE IF EXISTS audit_events;
DROP FUNCTION IF EXISTS prevent_auth_audit_event_mutation();

COMMIT;
