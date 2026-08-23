package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

var WikiURL string
var SearchURL string
var ImageServiceURL string
var AuthURL string
var ModerationURL string

func init() {
	if os.Getenv("FLY_APP_NAME") == "" {
		_ = godotenv.Load(".env")
	}

	apiURL := GetEnv("API_LAYER_URL", "http://127.0.0.1:2745/v1")
	WikiURL = fmt.Sprintf("%s/wiki", apiURL)
	SearchURL = fmt.Sprintf("%s/search", apiURL)
	AuthURL = fmt.Sprintf("%s/auth", apiURL)
	ModerationURL = fmt.Sprintf("%s/moderation", apiURL)
	ImageServiceURL = GetEnv("IMAGE_SERVICE_URL", "https://treveccabuddy.tp-images.workers.dev")
}

func GetEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
