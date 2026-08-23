package store

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"

	"github.com/google/uuid"
)

const (
	AuditEventUserRegistered     = "auth.user.registered"
	AuditEventLoginSucceeded     = "auth.login.succeeded"
	AuditEventLoginFailed        = "auth.login.failed"
	AuditEventRegistrationDenied = "auth.registration.denied"

	AuditReasonInvalidCredentials = "invalid_credentials"
	AuditReasonDomainNotAllowed   = "domain_not_allowed"
	AuditReasonNotWhitelisted     = "not_whitelisted"
	AuditReasonAlreadyRegistered  = "already_registered"
)

var auditEmailFingerprintPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func insertSuccessfulAuditEvent(ctx context.Context, executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, eventType string, userID, requestID uuid.UUID) error {
	if userID == uuid.Nil || requestID == uuid.Nil {
		return fmt.Errorf("invalid successful audit identity")
	}
	if eventType != AuditEventUserRegistered && eventType != AuditEventLoginSucceeded {
		return fmt.Errorf("invalid successful audit event type")
	}

	_, err := executor.ExecContext(ctx, `
		INSERT INTO audit_events (event_type, subject_user_id, request_id)
		VALUES ($1, $2, $3)
	`, eventType, userID, requestID)
	if err != nil {
		return fmt.Errorf("insert successful audit event: %w", err)
	}
	return nil
}

// RecordLoginSucceeded durably records a verified login before its token is returned.
func (s *Store) RecordLoginSucceeded(ctx context.Context, userID, requestID uuid.UUID) error {
	return insertSuccessfulAuditEvent(ctx, s.db, AuditEventLoginSucceeded, userID, requestID)
}

// RecordSecurityFailure aggregates matching attempts into an immutable audit event
// and caps new failure groups at 100 per minute. Events never contain a plaintext
// attempted email.
func (s *Store) RecordSecurityFailure(ctx context.Context, eventType string, requestID uuid.UUID, emailFingerprint, reason string) error {
	if eventType != AuditEventLoginFailed && eventType != AuditEventRegistrationDenied {
		return fmt.Errorf("invalid failure audit event type")
	}
	validReason := eventType == AuditEventLoginFailed && reason == AuditReasonInvalidCredentials
	validReason = validReason || eventType == AuditEventRegistrationDenied && (reason == AuditReasonDomainNotAllowed ||
		reason == AuditReasonNotWhitelisted ||
		reason == AuditReasonAlreadyRegistered)
	if requestID == uuid.Nil || !auditEmailFingerprintPattern.MatchString(emailFingerprint) || reason == "" {
		return fmt.Errorf("invalid failure audit event")
	}
	if !validReason {
		return fmt.Errorf("invalid failure audit reason")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin failure audit transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('auth-security-failure-write', 0))`); err != nil {
		return fmt.Errorf("lock failure audit event: %w", err)
	}

	var eventID uuid.UUID
	err = tx.QueryRowContext(ctx, `
		WITH recent AS (
			SELECT occurrences.audit_event_id
			FROM audit_event_occurrences occurrences
			JOIN audit_events events ON events.event_id = occurrences.audit_event_id
			WHERE events.event_type = $1
			  AND events.email_fingerprint = $2
			  AND events.reason = $3
			  AND occurrences.last_occurred_at > clock_timestamp() - INTERVAL '5 minutes'
			ORDER BY occurrences.last_occurred_at DESC
			LIMIT 1
			FOR UPDATE OF occurrences
		)
		UPDATE audit_event_occurrences occurrences
		SET occurrence_count = occurrence_count + 1,
		    last_occurred_at = clock_timestamp()
		FROM recent
		WHERE occurrences.audit_event_id = recent.audit_event_id
		RETURNING occurrences.audit_event_id
	`, eventType, emailFingerprint, reason).Scan(&eventID)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("increment failure audit occurrence: %w", err)
	}
	if err == nil {
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit failure audit occurrence: %w", err)
		}
		return nil
	}

	err = tx.QueryRowContext(ctx, `
		INSERT INTO audit_events (
			event_type, request_id, email_fingerprint, reason
		)
		SELECT $1, $2, $3, $4
		WHERE (
			SELECT count(*)
			FROM audit_events
			WHERE event_type IN ('auth.login.failed', 'auth.registration.denied')
			  AND occurred_at > clock_timestamp() - INTERVAL '1 minute'
		) < 100
		RETURNING event_id
	`, eventType, requestID, emailFingerprint, reason).Scan(&eventID)
	if err == sql.ErrNoRows {
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit suppressed failure audit event: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("insert failure audit event: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO audit_event_occurrences (audit_event_id)
		VALUES ($1)
	`, eventID); err != nil {
		return fmt.Errorf("insert failure audit occurrence: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit failure audit event: %w", err)
	}
	return nil
}
