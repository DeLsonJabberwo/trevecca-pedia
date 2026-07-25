-- Migration: Add immutable authentication audit events

BEGIN;

CREATE TABLE IF NOT EXISTS audit_events (
    event_id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    occurred_at        TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    event_type         TEXT NOT NULL,
    subject_user_id    UUID,
    request_id         UUID NOT NULL,
    email_fingerprint  TEXT,
    reason             TEXT,
    expires_at         TIMESTAMPTZ,
    metadata           JSONB NOT NULL DEFAULT '{}'::jsonb,
    CONSTRAINT chk_auth_audit_event_type CHECK (event_type IN (
        'auth.user.registered',
        'auth.login.succeeded',
        'auth.login.failed',
        'auth.registration.denied'
    )),
    CONSTRAINT chk_auth_audit_fingerprint CHECK (
        email_fingerprint IS NULL OR email_fingerprint ~ '^[0-9a-f]{64}$'
    ),
    CONSTRAINT chk_auth_audit_reason_nonempty CHECK (
        reason IS NULL OR btrim(reason) <> ''
    ),
    CONSTRAINT chk_auth_audit_metadata_object CHECK (jsonb_typeof(metadata) = 'object'),
    CONSTRAINT chk_auth_audit_event_shape CHECK (
        (
            event_type IN ('auth.user.registered', 'auth.login.succeeded')
            AND subject_user_id IS NOT NULL
            AND email_fingerprint IS NULL
            AND reason IS NULL
            AND expires_at IS NULL
        ) OR (
            event_type IN ('auth.login.failed', 'auth.registration.denied')
            AND subject_user_id IS NULL
            AND email_fingerprint IS NOT NULL
            AND reason IS NOT NULL
            AND expires_at IS NOT NULL
            AND (
                (event_type = 'auth.login.failed' AND reason = 'invalid_credentials')
                OR (event_type = 'auth.registration.denied' AND reason IN (
                    'domain_not_allowed', 'not_whitelisted', 'already_registered'
                ))
            )
        )
    )
);

CREATE INDEX IF NOT EXISTS idx_auth_audit_events_chronological
ON audit_events (occurred_at DESC, event_id DESC);

CREATE INDEX IF NOT EXISTS idx_auth_audit_events_subject
ON audit_events (subject_user_id, occurred_at DESC, event_id DESC)
WHERE subject_user_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_auth_audit_events_request
ON audit_events (request_id);

CREATE INDEX IF NOT EXISTS idx_auth_audit_events_failure_deduplication
ON audit_events (event_type, email_fingerprint, reason, occurred_at DESC)
WHERE email_fingerprint IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_auth_audit_events_expiration
ON audit_events (expires_at)
WHERE expires_at IS NOT NULL;

CREATE OR REPLACE FUNCTION prevent_auth_audit_event_mutation()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'DELETE'
       AND current_setting('app.auth_audit_retention_purge', true) = 'on' THEN
        RETURN NULL;
    END IF;

    RAISE EXCEPTION 'audit_events is append-only'
        USING ERRCODE = '55000';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_auth_audit_events_immutable ON audit_events;
CREATE TRIGGER trg_auth_audit_events_immutable
BEFORE UPDATE OR DELETE OR TRUNCATE ON audit_events
FOR EACH STATEMENT EXECUTE FUNCTION prevent_auth_audit_event_mutation();

CREATE OR REPLACE FUNCTION purge_expired_auth_audit_events()
RETURNS BIGINT AS $$
DECLARE
    deleted_count BIGINT;
BEGIN
    PERFORM set_config('app.auth_audit_retention_purge', 'on', true);
    DELETE FROM audit_events
    WHERE expires_at IS NOT NULL
      AND expires_at <= clock_timestamp();
    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    RETURN deleted_count;
END;
$$ LANGUAGE plpgsql;

COMMIT;
