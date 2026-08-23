package config

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

var WikiServiceURL string
var SearchServiceURL string
var ImageServiceURL string
var AuthServiceURL string
var ModerationServiceURL string

var ProxyClient = &http.Client{
	Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		MaxConnsPerHost:     20,
		IdleConnTimeout:     90 * time.Second,
	},
}

func init() {
	if os.Getenv("FLY_APP_NAME") == "" {
		_ = godotenv.Load()
	}
	WikiServiceURL = GetEnv("WIKI_SERVICE_URL", "http://127.0.0.1:9454")
	SearchServiceURL = GetEnv("SEARCH_SERVICE_URL", "http://127.0.0.1:7724")
	AuthServiceURL = GetEnv("AUTH_SERVICE_URL", "http://127.0.0.1:8083")
	ModerationServiceURL = GetEnv("MODERATION_SERVICE_URL", "http://127.0.0.1:6633")
}

// Note: To use external URLs for auto-start functionality, set these env vars:
// WIKI_SERVICE_URL=https://trevecca-pedia-wiki.fly.dev
// SEARCH_SERVICE_URL=https://trevecca-pedia-search.fly.dev

func GetEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func GetJWTSecret() string {
	return getRequiredEnv("JWT_SECRET")
}

func GetWikiServiceToken() string {
	return getRequiredEnv("WIKI_SERVICE_TOKEN")
}

func GetModerationServiceToken() string {
	return getRequiredEnv("MODERATION_SERVICE_TOKEN")
}

func getRequiredEnv(key string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		panic(fmt.Sprintf("%s environment variable is required", key))
	}
	return value
}
