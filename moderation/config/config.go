package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

func init() {
	_ = godotenv.Load()
}

func GetWikiDatabaseURL() string {
	if value := strings.TrimSpace(os.Getenv("WIKI_DATABASE_URL")); value != "" {
		return value
	}
	return fmt.Sprintf("host=%s port=%s dbname=%s user=%s password=%s sslmode=disable",
		GetEnv("WIKI_DB_HOST", "localhost"), GetEnv("WIKI_DB_PORT", "5432"),
		GetEnv("WIKI_DB_NAME", "wiki"), GetEnv("WIKI_DB_USER", "wiki_user"),
		GetEnv("WIKI_DB_PASSWORD", "myatt"))
}

func GetAuthDatabaseURL() string {
	if value := strings.TrimSpace(os.Getenv("AUTH_DATABASE_URL")); value != "" {
		return value
	}
	return fmt.Sprintf("host=%s port=%s dbname=%s user=%s password=%s sslmode=disable",
		GetEnv("AUTH_DB_HOST", "localhost"), GetEnv("AUTH_DB_PORT", "5433"),
		GetEnv("AUTH_DB_NAME", "auth"), GetEnv("AUTH_DB_USER", "auth_user"),
		GetEnv("AUTH_DB_PASSWORD", "change_me_in_production"))
}

func GetModerationServiceToken() string {
	value := strings.TrimSpace(os.Getenv("MODERATION_SERVICE_TOKEN"))
	if value == "" {
		panic("MODERATION_SERVICE_TOKEN environment variable is required")
	}
	return value
}

func GetEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
