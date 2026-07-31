package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type auditExecutorStub struct {
	args []any
	err  error
}

func (s *auditExecutorStub) ExecContext(_ context.Context, _ string, args ...any) (sql.Result, error) {
	s.args = args
	return nil, s.err
}

func TestInsertSuccessfulAuditEvent(t *testing.T) {
	executor := &auditExecutorStub{}
	userID := uuid.New()
	requestID := uuid.New()

	if err := insertSuccessfulAuditEvent(context.Background(), executor, AuditEventLoginSucceeded, userID, requestID); err != nil {
		t.Fatalf("insert successful audit event: %v", err)
	}
	if len(executor.args) != 3 {
		t.Fatalf("expected three query arguments, got %d", len(executor.args))
	}
	if executor.args[0] != AuditEventLoginSucceeded || executor.args[1] != userID || executor.args[2] != requestID {
		t.Fatalf("unexpected audit query arguments: %#v", executor.args)
	}
}

func TestInsertSuccessfulAuditEventValidatesIdentity(t *testing.T) {
	executor := &auditExecutorStub{}
	if err := insertSuccessfulAuditEvent(context.Background(), executor, AuditEventLoginSucceeded, uuid.Nil, uuid.New()); err == nil {
		t.Fatal("expected a nil user ID to be rejected")
	}
	if len(executor.args) != 0 {
		t.Fatal("invalid audit event reached the database")
	}
}

func TestInsertSuccessfulAuditEventWrapsDatabaseError(t *testing.T) {
	executor := &auditExecutorStub{err: errors.New("database unavailable")}
	err := insertSuccessfulAuditEvent(context.Background(), executor, AuditEventUserRegistered, uuid.New(), uuid.New())
	if err == nil {
		t.Fatal("expected the database error to be returned")
	}
}
