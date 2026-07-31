package http

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"auth/internal/auth"
	"auth/internal/logging"
	"auth/internal/store"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const allowedEmailDomain = "@trevecca.edu"

// AuthHandlers handles authentication endpoints
type AuthHandlers struct {
	store         authStore
	jwtService    tokenGenerator
	fingerprinter *auth.EmailFingerprinter
}

type authStore interface {
	GetUserByEmail(context.Context, string) (*store.User, error)
	GetUserRoles(context.Context, uuid.UUID) ([]string, error)
	IsEmailWhitelisted(context.Context, string) (bool, error)
	RegisterUser(context.Context, string, string, string, uuid.UUID) (*store.User, []string, error)
	RecordLoginSucceeded(context.Context, uuid.UUID, uuid.UUID) error
	RecordSecurityFailure(context.Context, string, uuid.UUID, string, string) error
	GetUserByUsername(context.Context, string) (*store.User, error)
}

type tokenGenerator interface {
	GenerateToken(uuid.UUID, string, []string) (string, error)
}

// NewAuthHandlers creates a new auth handlers instance
func NewAuthHandlers(store authStore, jwtService tokenGenerator, fingerprinter *auth.EmailFingerprinter) *AuthHandlers {
	return &AuthHandlers{
		store:         store,
		jwtService:    jwtService,
		fingerprinter: fingerprinter,
	}
}

// LoginRequest represents the login request body
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// LoginResponse represents the login response
type LoginResponse struct {
	AccessToken string               `json:"accessToken"`
	User        *store.UserWithRoles `json:"user"`
}

// RegisterRequest represents the registration request body
type RegisterRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
}

// Login handles user login
func (h *AuthHandlers) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request format"})
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	requestID, err := auditRequestID(c)
	if err != nil {
		logging.LogServerError(c, "read_request_id", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	// Get user by email
	user, err := h.store.GetUserByEmail(c.Request.Context(), req.Email)
	if err != nil {
		if !errors.Is(err, store.ErrUserNotFound) {
			logging.LogServerError(c, "get_user_by_email", http.StatusInternalServerError)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
			return
		}
		h.recordSecurityFailure(c, store.AuditEventLoginFailed, requestID, req.Email, store.AuditReasonInvalidCredentials)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	// Verify password
	if err := auth.VerifyPassword(user.PasswordHash, req.Password); err != nil {
		h.recordSecurityFailure(c, store.AuditEventLoginFailed, requestID, req.Email, store.AuditReasonInvalidCredentials)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	// Get user roles
	roles, err := h.store.GetUserRoles(c.Request.Context(), user.ID)
	if err != nil {
		logging.LogServerError(c, "get_user_roles", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	// Generate JWT token
	token, err := h.jwtService.GenerateToken(user.ID, user.Email, roles)
	if err != nil {
		logging.LogServerError(c, "generate_token", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	if err := h.store.RecordLoginSucceeded(c.Request.Context(), user.ID, requestID); err != nil {
		logging.LogServerError(c, "record_login_audit", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	c.JSON(http.StatusOK, LoginResponse{
		AccessToken: token,
		User: &store.UserWithRoles{
			ID:    user.ID,
			Email: user.Email,
			Roles: roles,
		},
	})
}

// Register handles user registration
func (h *AuthHandlers) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request format - email required and password must be at least 8 characters"})
		return
	}

	// Normalize email to lowercase for consistent DB lookups
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	requestID, err := auditRequestID(c)
	if err != nil {
		logging.LogServerError(c, "read_request_id", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	// Validate email domain
	if !strings.HasSuffix(req.Email, allowedEmailDomain) {
		h.recordSecurityFailure(c, store.AuditEventRegistrationDenied, requestID, req.Email, store.AuditReasonDomainNotAllowed)
		c.JSON(http.StatusBadRequest, gin.H{"error": "only @trevecca.edu email addresses are allowed"})
		return
	}

	// Check email whitelist
	whitelisted, err := h.store.IsEmailWhitelisted(c.Request.Context(), req.Email)
	if err != nil {
		logging.LogServerError(c, "check_email_whitelist", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	if !whitelisted {
		h.recordSecurityFailure(c, store.AuditEventRegistrationDenied, requestID, req.Email, store.AuditReasonNotWhitelisted)
		c.JSON(http.StatusForbidden, gin.H{"error": "this email is not authorized to register"})
		return
	}

	// Check if user already exists
	existingUser, err := h.store.GetUserByEmail(c.Request.Context(), req.Email)
	if err == nil && existingUser != nil {
		h.recordSecurityFailure(c, store.AuditEventRegistrationDenied, requestID, req.Email, store.AuditReasonAlreadyRegistered)
		c.JSON(http.StatusConflict, gin.H{"error": "user with this email already exists"})
		return
	}
	if err != nil && !errors.Is(err, store.ErrUserNotFound) {
		logging.LogServerError(c, "get_user_by_email", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	// Hash password
	hashedPassword, err := auth.HashPassword(req.Password)
	if err != nil {
		logging.LogServerError(c, "hash_password", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	// Create user and assign contributor role atomically in one transaction
	user, roles, err := h.store.RegisterUser(c.Request.Context(), req.Email, hashedPassword, "contributor", requestID)
	if err != nil {
		logging.LogServerError(c, "register_user", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	// Generate JWT token so user is logged in after registration
	token, err := h.jwtService.GenerateToken(user.ID, user.Email, roles)
	if err != nil {
		logging.LogServerError(c, "generate_token", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	c.JSON(http.StatusCreated, LoginResponse{
		AccessToken: token,
		User: &store.UserWithRoles{
			ID:    user.ID,
			Email: user.Email,
			Roles: roles,
		},
	})
}

func auditRequestID(c *gin.Context) (uuid.UUID, error) {
	return uuid.Parse(logging.RequestIDFromContext(c.Request.Context()))
}

func (h *AuthHandlers) recordSecurityFailure(c *gin.Context, eventType string, requestID uuid.UUID, email, reason string) {
	fingerprint := h.fingerprinter.Fingerprint(email)
	if err := h.store.RecordSecurityFailure(c.Request.Context(), eventType, requestID, fingerprint, reason); err != nil {
		logging.LogServerError(c, "record_security_audit", http.StatusInternalServerError)
	}
}

// Me handles getting current user info
func (h *AuthHandlers) Me(c *gin.Context) {
	// Get claims from context (set by AuthMiddleware)
	claimsValue, exists := c.Get("claims")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	claims, ok := claimsValue.(*auth.Claims)
	if !ok {
		logging.LogServerError(c, "read_claims", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	// Return user info from claims
	c.JSON(http.StatusOK, store.UserWithRoles{
		ID:    claims.UserID,
		Email: claims.Email,
		Roles: claims.Roles,
	})
}

// User handles getting user info by username
func (h *AuthHandlers) User(c *gin.Context) {
	username := c.Param("username")
	if username == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username required"})
		return
	}

	// Get user by username (email prefix)
	user, err := h.store.GetUserByUsername(c.Request.Context(), username)
	if err != nil {
		if errors.Is(err, store.ErrUserNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}
		logging.LogServerError(c, "get_user", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	// Get user roles
	roles, err := h.store.GetUserRoles(c.Request.Context(), user.ID)
	if err != nil {
		logging.LogServerError(c, "get_user_roles", http.StatusInternalServerError)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	c.JSON(http.StatusOK, store.UserWithRoles{
		ID:        user.ID,
		Email:     user.Email,
		Roles:     roles,
		CreatedAt: user.CreatedAt,
	})
}

// HealthCheck handles health check endpoint
func HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
