package main

import (
	"context"
	"database/sql"
	"os"
	"time"

	"auth/internal/auth"
	"auth/internal/config"
	httphandler "auth/internal/http"
	"auth/internal/logging"
	"auth/internal/store"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	logger := logging.NewLogger()
	if err != nil {
		logger.Error("configuration unavailable")
		os.Exit(1)
	}

	// Connect to database
	db, err := sql.Open("postgres", cfg.DatabaseURL())
	if err != nil {
		logger.Error("database unavailable")
		os.Exit(1)
	}
	defer db.Close()

	// Test database connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		logger.Error("database unavailable")
		os.Exit(1)
	}

	logger.Info("database connected")

	// Initialize store
	dataStore := store.NewStore(db)

	// Initialize JWT service
	jwtService := auth.NewJWTService(cfg.JWTSecret, cfg.JWTExpHours)
	fingerprinter, err := auth.NewEmailFingerprinter(cfg.AuditHMACKey)
	if err != nil {
		logger.Error("audit configuration unavailable")
		os.Exit(1)
	}

	// Seed dev user if configured
	if cfg.DevSeed {
		logger.Warn("development seed enabled")
		if err := seedDevUser(context.Background(), dataStore); err != nil {
			logger.Error("development user seed failed")
		} else {
			logger.Info("development user seeded")
		}
		if err := seedModUser(context.Background(), dataStore); err != nil {
			logger.Error("development moderator seed failed")
		} else {
			logger.Info("development moderator seeded")
		}
		if err := seedAdminUser(context.Background(), dataStore); err != nil {
			logger.Error("development admin seed failed")
		} else {
			logger.Info("development admin seeded")
		}
	}

	// Setup router
	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = gin.DebugMode
	}
	gin.SetMode(mode)

	router := httphandler.SetupRouter(dataStore, jwtService, fingerprinter, cfg.CORSOrigins, logger)

	// Start server
	if err := router.Run(":" + cfg.Port); err != nil {
		logger.Error("server stopped")
		os.Exit(1)
	}
}

func seedDevUser(ctx context.Context, dataStore *store.Store) error {
	// Check if dev user already exists
	_, err := dataStore.GetUserByEmail(ctx, "dev@trevecca.edu")
	if err == nil {
		// User already exists
		return nil
	}

	// Hash password
	hashedPassword, err := auth.HashPassword("devpass")
	if err != nil {
		return err
	}

	// Create user
	user, err := dataStore.CreateUser(ctx, "dev@trevecca.edu", hashedPassword)
	if err != nil {
		return err
	}

	// Get contributor role
	role, err := dataStore.GetRoleByName(ctx, "contributor")
	if err != nil {
		return err
	}

	// Add contributor role to user
	return dataStore.AddUserRole(ctx, user.ID, role.ID)
}

func seedModUser(ctx context.Context, dataStore *store.Store) error {
	_, err := dataStore.GetUserByEmail(ctx, "mod@trevecca.edu")
	if err == nil {
		return nil
	}
	hashedPassword, err := auth.HashPassword("modpass")
	if err != nil {
		return err
	}
	user, err := dataStore.CreateUser(ctx, "mod@trevecca.edu", hashedPassword)
	if err != nil {
		return err
	}
	contributorRole, err := dataStore.GetRoleByName(ctx, "contributor")
	if err != nil {
		return err
	}
	moderatorRole, err := dataStore.GetRoleByName(ctx, "moderator")
	if err != nil {
		return err
	}
	err = dataStore.AddUserRole(ctx, user.ID, contributorRole.ID)
	if err != nil {
		return err
	}
	return dataStore.AddUserRole(ctx, user.ID, moderatorRole.ID)
}

func seedAdminUser(ctx context.Context, dataStore *store.Store) error {
	_, err := dataStore.GetUserByEmail(ctx, "admin@trevecca.edu")
	if err == nil {
		return nil
	}
	hashedPassword, err := auth.HashPassword("adminpass")
	if err != nil {
		return err
	}
	user, err := dataStore.CreateUser(ctx, "admin@trevecca.edu", hashedPassword)
	if err != nil {
		return err
	}
	contributorRole, err := dataStore.GetRoleByName(ctx, "contributor")
	if err != nil {
		return err
	}
	moderatorRole, err := dataStore.GetRoleByName(ctx, "moderator")
	if err != nil {
		return err
	}
	adminRole, err := dataStore.GetRoleByName(ctx, "admin")
	if err != nil {
		return err
	}
	err = dataStore.AddUserRole(ctx, user.ID, contributorRole.ID)
	if err != nil {
		return err
	}
	err = dataStore.AddUserRole(ctx, user.ID, moderatorRole.ID)
	if err != nil {
		return err
	}
	return dataStore.AddUserRole(ctx, user.ID, adminRole.ID)
}
