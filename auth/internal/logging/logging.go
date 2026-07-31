package logging

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	requestIDKey     = "request_id"
	requestLoggerKey = "request_logger"
)

type requestIDContextKey struct{}

func NewLogger() *slog.Logger {
	environment := os.Getenv("APP_ENV")
	if environment == "" {
		environment = "development"
	}

	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel(),
	})).With(
		"service", "auth",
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
		c.Writer.Header().Set("X-Request-ID", requestID)
		c.Set(requestIDKey, requestID)
		c.Request = c.Request.WithContext(ContextWithRequestID(c.Request.Context(), requestID))
		requestLogger := logger.With("request_id", requestID)
		c.Set(requestLoggerKey, requestLogger)

		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}

		requestLogger.Info("request completed",
			"method", c.Request.Method,
			"route", route,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(started).Milliseconds(),
		)
	}
}

func LogServerError(c *gin.Context, operation string, status int) {
	if status < http.StatusInternalServerError {
		return
	}

	logger, ok := c.Get(requestLoggerKey)
	if !ok {
		return
	}

	requestLogger, ok := logger.(*slog.Logger)
	if !ok {
		return
	}

	requestLogger.Error("auth operation failed",
		"operation", operation,
		"status", status,
	)
}

func StructuredRecovery(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				stack := string(debug.Stack())
				if requestLogger, ok := c.Get(requestLoggerKey); ok {
					if requestLogger, ok := requestLogger.(*slog.Logger); ok {
						requestLogger.Error("request panic recovered", "panic", recovered, "stack", stack, "status", http.StatusInternalServerError)
						if gin.IsDebugging() || os.Getenv("APP_ENV") == "development" {
							fmt.Fprintf(gin.DefaultErrorWriter, "panic: %v\n%s", recovered, stack)
						}
						c.AbortWithStatus(http.StatusInternalServerError)
						return
					}
				}
				logger.Error("request panic recovered", "panic", recovered, "stack", stack, "status", http.StatusInternalServerError)
				if gin.IsDebugging() || os.Getenv("APP_ENV") == "development" {
					fmt.Fprintf(gin.DefaultErrorWriter, "panic: %v\n%s", recovered, stack)
				}
				c.AbortWithStatus(http.StatusInternalServerError)
			}
		}()

		c.Next()
	}
}

func ContextWithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDContextKey{}, requestID)
}

func RequestIDFromContext(ctx context.Context) string {
	requestID, _ := ctx.Value(requestIDContextKey{}).(string)
	return requestID
}
