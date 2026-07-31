-- Rollback: Remove immutable wiki audit events
-- WARNING: This permanently deletes all persisted audit history.

BEGIN;

DROP TABLE IF EXISTS audit_events;
DROP FUNCTION IF EXISTS prevent_audit_event_mutation();

COMMIT;
