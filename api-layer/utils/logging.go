package utils

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const requestLoggerKey = "request_logger"

func NewLogger() *slog.Logger {
	environment := os.Getenv("APP_ENV")
	if environment == "" {
		environment = "development"
	}

	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel(),
	})).With(
		"service", "api-layer",
		"environment", environment,
	)
}

func logLevel() slog.Level {
	level := slog.LevelInfo
	if value := os.Getenv("LOG_LEVEL"); value != "" {
		if err := level.UnmarshalText([]byte(value)); err != nil {
			return slog.LevelInfo
		}
	}
	return level
}

func RequestCompletionLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()

		requestID := c.GetHeader("X-Request-ID")
		if uuid.Validate(requestID) != nil {
			requestID = uuid.NewString()
		}
		c.Header("X-Request-ID", requestID)
		requestLogger := logger.With("request_id", requestID)
		c.Set(requestLoggerKey, requestLogger)

		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}

		if c.Writer.Status() >= http.StatusInternalServerError {
			requestLogger.Error("api operation failed",
				"operation", route,
				"status", c.Writer.Status(),
			)
		}

		requestLogger.Info("request completed",
			"method", c.Request.Method,
			"route", route,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(started).Milliseconds(),
		)
	}
}

func StructuredRecovery(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recover() != nil {
				if requestLogger, ok := c.Get(requestLoggerKey); ok {
					if requestLogger, ok := requestLogger.(*slog.Logger); ok {
						requestLogger.Error("request panic recovered")
						c.AbortWithStatus(http.StatusInternalServerError)
						return
					}
				}
				logger.Error("request panic recovered")
				c.AbortWithStatus(http.StatusInternalServerError)
			}
		}()

		c.Next()
	}
}
