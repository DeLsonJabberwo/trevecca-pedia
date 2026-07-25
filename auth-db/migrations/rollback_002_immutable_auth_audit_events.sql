-- Rollback: Remove authentication audit events

BEGIN;

DROP FUNCTION IF EXISTS purge_expired_auth_audit_events();
DROP TABLE IF EXISTS audit_events;
DROP FUNCTION IF EXISTS prevent_auth_audit_event_mutation();

COMMIT;
