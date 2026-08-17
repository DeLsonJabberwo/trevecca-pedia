BEGIN;

DROP TRIGGER IF EXISTS trg_notify_wiki_audit_event ON audit_events;
DROP FUNCTION IF EXISTS notify_wiki_audit_event();

COMMIT;
