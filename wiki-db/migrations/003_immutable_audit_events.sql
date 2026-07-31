-- Migration: Add immutable wiki audit events
-- Adds durable actor/request attribution for page mutation history

BEGIN;

CREATE TABLE IF NOT EXISTS audit_events (
    event_id        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    occurred_at     TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    event_type      TEXT NOT NULL,
    actor_id        UUID NOT NULL,
    actor_email     TEXT NOT NULL,
    request_id      UUID NOT NULL,
    resource_type   TEXT NOT NULL,
    resource_id     UUID NOT NULL,
    metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
    CONSTRAINT chk_audit_event_type_nonempty CHECK (btrim(event_type) <> ''),
    CONSTRAINT chk_audit_actor_email_nonempty CHECK (btrim(actor_email) <> ''),
    CONSTRAINT chk_audit_resource_type_nonempty CHECK (btrim(resource_type) <> ''),
    CONSTRAINT chk_audit_metadata_object CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE INDEX IF NOT EXISTS idx_audit_events_chronological
ON audit_events (occurred_at DESC, event_id DESC);

CREATE INDEX IF NOT EXISTS idx_audit_events_resource
ON audit_events (resource_type, resource_id, occurred_at DESC, event_id DESC);

CREATE INDEX IF NOT EXISTS idx_audit_events_actor
ON audit_events (actor_id, occurred_at DESC, event_id DESC);

CREATE INDEX IF NOT EXISTS idx_audit_events_request
ON audit_events (request_id);

CREATE OR REPLACE FUNCTION prevent_audit_event_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'audit_events is append-only'
        USING ERRCODE = '55000';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_audit_events_immutable ON audit_events;
CREATE TRIGGER trg_audit_events_immutable
BEFORE UPDATE OR DELETE OR TRUNCATE ON audit_events
FOR EACH STATEMENT EXECUTE FUNCTION prevent_audit_event_mutation();

COMMIT;
