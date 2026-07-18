package main

import (
	"moderation/config"
	"moderation/utils"
	"os"

	"github.com/gin-gonic/gin"
)

func main() {
	logger := utils.NewLogger()

	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = gin.DebugMode
	}
	gin.SetMode(mode)

	r := gin.New()
	r.Use(utils.RequestCompletionLogger(logger), utils.StructuredRecovery(logger))
	r.SetTrustedProxies(nil)

	port := config.GetEnv("MOD_SERVICE_PORT", "6633")
	r.Run(":" + port)
}
