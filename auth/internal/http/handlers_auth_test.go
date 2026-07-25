package http

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"auth/internal/auth"
	"auth/internal/logging"
	"auth/internal/store"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type authStoreStub struct {
	user                *store.User
	userErr             error
	roles               []string
	rolesErr            error
	whitelisted         bool
	registerUser        *store.User
	registerRoles       []string
	registeredRequestID uuid.UUID
	loginAuditUserID    uuid.UUID
	loginAuditRequestID uuid.UUID
	loginAuditErr       error
	failureEventType    string
	failureRequestID    uuid.UUID
	failureFingerprint  string
	failureReason       string
}

func (s *authStoreStub) GetUserByEmail(context.Context, string) (*store.User, error) {
	return s.user, s.userErr
}

func (s *authStoreStub) GetUserRoles(context.Context, uuid.UUID) ([]string, error) {
	return s.roles, s.rolesErr
}

func (s *authStoreStub) IsEmailWhitelisted(context.Context, string) (bool, error) {
	return s.whitelisted, nil
}

func (s *authStoreStub) RegisterUser(_ context.Context, _, _, _ string, requestID uuid.UUID) (*store.User, []string, error) {
	s.registeredRequestID = requestID
	return s.registerUser, s.registerRoles, nil
}

func (s *authStoreStub) RecordLoginSucceeded(_ context.Context, userID, requestID uuid.UUID) error {
	s.loginAuditUserID = userID
	s.loginAuditRequestID = requestID
	return s.loginAuditErr
}

func (s *authStoreStub) RecordSecurityFailure(_ context.Context, eventType string, requestID uuid.UUID, fingerprint, reason string) error {
	s.failureEventType = eventType
	s.failureRequestID = requestID
	s.failureFingerprint = fingerprint
	s.failureReason = reason
	return nil
}

func (s *authStoreStub) GetUserByUsername(context.Context, string) (*store.User, error) {
	return s.user, s.userErr
}

type tokenGeneratorStub struct {
	token string
	err   error
}

func (s tokenGeneratorStub) GenerateToken(uuid.UUID, string, []string) (string, error) {
	return s.token, s.err
}

func newTestAuthHandlers(t *testing.T, dataStore authStore) *AuthHandlers {
	t.Helper()
	fingerprinter, err := auth.NewEmailFingerprinter("test-audit-key-with-at-least-32-characters")
	if err != nil {
		t.Fatalf("create email fingerprinter: %v", err)
	}
	return NewAuthHandlers(dataStore, tokenGeneratorStub{token: "signed-token"}, fingerprinter)
}

func newAuthContext(body string, requestID uuid.UUID) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest("POST", "/", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request = c.Request.WithContext(logging.ContextWithRequestID(c.Request.Context(), requestID.String()))
	return c, recorder
}

func TestLoginRecordsSuccessfulAuditBeforeResponse(t *testing.T) {
	requestID := uuid.New()
	userID := uuid.New()
	dataStore := &authStoreStub{
		user:  &store.User{ID: userID, Email: "student@trevecca.edu", PasswordHash: mustHashPassword(t, "password123")},
		roles: []string{"contributor"},
	}
	handlers := newTestAuthHandlers(t, dataStore)
	c, recorder := newAuthContext(`{"email":"STUDENT@trevecca.edu","password":"password123"}`, requestID)

	handlers.Login(c)

	if recorder.Code != 200 {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	if dataStore.loginAuditUserID != userID || dataStore.loginAuditRequestID != requestID {
		t.Fatal("successful login audit did not receive the user and request IDs")
	}
}

func TestLoginFailureStoresOnlyEmailFingerprint(t *testing.T) {
	requestID := uuid.New()
	dataStore := &authStoreStub{userErr: store.ErrUserNotFound}
	handlers := newTestAuthHandlers(t, dataStore)
	c, recorder := newAuthContext(`{"email":"missing@trevecca.edu","password":"not-secret"}`, requestID)

	handlers.Login(c)

	if recorder.Code != 401 {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
	if dataStore.failureEventType != store.AuditEventLoginFailed || dataStore.failureReason != store.AuditReasonInvalidCredentials {
		t.Fatal("failed login audit did not use the expected event and reason")
	}
	if dataStore.failureRequestID != requestID || len(dataStore.failureFingerprint) != 64 {
		t.Fatal("failed login audit did not receive safe request context")
	}
	if strings.Contains(dataStore.failureFingerprint, "missing@trevecca.edu") {
		t.Fatal("failed login audit retained the plaintext attempted email")
	}
}

func TestLoginFailsClosedWhenSuccessAuditCannotBeRecorded(t *testing.T) {
	dataStore := &authStoreStub{
		user:          &store.User{ID: uuid.New(), Email: "student@trevecca.edu", PasswordHash: mustHashPassword(t, "password123")},
		roles:         []string{"contributor"},
		loginAuditErr: errors.New("database unavailable"),
	}
	handlers := newTestAuthHandlers(t, dataStore)
	c, recorder := newAuthContext(`{"email":"student@trevecca.edu","password":"password123"}`, uuid.New())

	handlers.Login(c)

	if recorder.Code != 500 {
		t.Fatalf("expected status 500, got %d", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), "signed-token") {
		t.Fatal("token was exposed after the success audit failed")
	}
}

func TestLoginDatabaseErrorIsNotAnInvalidCredentialEvent(t *testing.T) {
	dataStore := &authStoreStub{userErr: errors.New("database unavailable")}
	handlers := newTestAuthHandlers(t, dataStore)
	c, recorder := newAuthContext(`{"email":"student@trevecca.edu","password":"password123"}`, uuid.New())

	handlers.Login(c)

	if recorder.Code != 500 {
		t.Fatalf("expected status 500, got %d", recorder.Code)
	}
	if dataStore.failureEventType != "" {
		t.Fatal("database failure was recorded as an invalid credential event")
	}
}

func TestRegistrationPassesRequestIDIntoAtomicStoreOperation(t *testing.T) {
	requestID := uuid.New()
	user := &store.User{ID: uuid.New(), Email: "student@trevecca.edu"}
	dataStore := &authStoreStub{
		userErr:       store.ErrUserNotFound,
		whitelisted:   true,
		registerUser:  user,
		registerRoles: []string{"contributor"},
	}
	handlers := newTestAuthHandlers(t, dataStore)
	c, recorder := newAuthContext(`{"email":"student@trevecca.edu","password":"password123"}`, requestID)

	handlers.Register(c)

	if recorder.Code != 201 {
		t.Fatalf("expected status 201, got %d", recorder.Code)
	}
	if dataStore.registeredRequestID != requestID {
		t.Fatal("registration did not pass its request ID into RegisterUser")
	}
}

func mustHashPassword(t *testing.T, password string) string {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	return hash
}
