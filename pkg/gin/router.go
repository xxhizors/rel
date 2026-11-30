package gin

import (
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"github.com/xxhizors/rel/pkg/log"
	"github.com/xxhizors/rel/pkg/metrics"
)

func NewRouter() *gin.Engine {
	router := gin.Default()

	corsConfig := cors.DefaultConfig()
	corsConfig.AllowOrigins = []string{"*"}
	corsConfig.AllowMethods = []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"}
	corsConfig.AllowHeaders = []string{"*"}
	corsConfig.AllowCredentials = true
	corsConfig.MaxAge = 12 * time.Hour

	router.Use(cors.New(corsConfig))
	router.Use(log.RecoveryMiddleware())
	router.Use(metrics.OpenTelemetrySpanMiddleware())
	logMiddleware := log.NewLogMiddleware()
	router.Use(logMiddleware.LogMiddleware())
	return router
}
