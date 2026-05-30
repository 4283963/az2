package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"customs-go-core/client"
	"customs-go-core/config"
	"customs-go-core/database"
	"customs-go-core/engine"
	"customs-go-core/handler"
	"customs-go-core/middleware"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/time/rate"
)

func main() {
	logger := initLogger()
	defer logger.Sync()

	cfg := config.Load()

	if err := database.Init(cfg, logger); err != nil {
		logger.Fatal("Failed to initialize database", zap.Error(err))
	}
	defer database.Close()

	taxEngine := engine.NewTaxEngine(logger)
	blacklistEngine := engine.NewBlacklistEngine(logger)
	javaClient := client.NewJavaGatewayClient(cfg, logger)
	emailClient := client.NewEmailClient(cfg, logger)

	circuitBreaker := middleware.NewCircuitBreaker(
		"java-gateway",
		20,
		30*time.Second,
		5,
	)

	declareHandler := handler.NewDeclareHandler(taxEngine, blacklistEngine, javaClient, emailClient, circuitBreaker, logger)
	blacklistHandler := handler.NewBlacklistHandler(blacklistEngine, logger)

	globalLimiter := middleware.NewGlobalRateLimiter(
		rate.Limit(cfg.RateLimit),
		cfg.RateLimit/2,
		logger,
	)

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(globalLimiter.LimitMiddleware())
	r.Use(gin.LoggerWithFormatter(func(param gin.LogFormatterParams) string {
		return fmt.Sprintf("%s - [%s] \"%s %s %s %d %s \"%s\" %s\"\n",
			param.ClientIP,
			param.TimeStamp.Format(time.RFC1123),
			param.Method,
			param.Path,
			param.Request.Proto,
			param.StatusCode,
			param.Latency,
			param.Request.UserAgent(),
			param.ErrorMessage,
		)
	}))

	api := r.Group("/api/v1")
	{
		api.POST("/declare", declareHandler.Declare)
		api.GET("/declaration/:id", declareHandler.GetDeclaration)

		blacklist := api.Group("/blacklist")
		{
			blacklist.GET("/words", blacklistHandler.GetSensitiveWords)
			blacklist.POST("/words", blacklistHandler.AddSensitiveWord)
			blacklist.DELETE("/words/:word", blacklistHandler.RemoveSensitiveWord)
			blacklist.GET("/regions", blacklistHandler.GetSensitiveRegions)
			blacklist.POST("/regions", blacklistHandler.AddSensitiveRegion)
			blacklist.DELETE("/regions/:country", blacklistHandler.RemoveSensitiveRegion)
			blacklist.POST("/reload", blacklistHandler.ReloadBlacklist)
		}
	}

	r.GET("/health", func(c *gin.Context) {
		cbState := middleware.StateClosed
		if circuitBreaker != nil {
			cbState = circuitBreaker.State()
		}
		c.JSON(200, gin.H{
			"status":          "ok",
			"time":            time.Now().Format(time.RFC3339),
			"circuitBreaker":  cbState.String(),
			"dbPoolStats":     getDBPoolStats(),
		})
	})

	serverAddr := ":" + cfg.ServerPort
	srv := &http.Server{
		Addr:         serverAddr,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Info("Starting HTTP server",
			zap.String("addr", serverAddr),
			zap.Int("rateLimit", cfg.RateLimit),
			zap.Int32("dbMaxConns", cfg.DBMaxConns),
			zap.Int("javaHttpMaxIdlePerHost", cfg.JavaHTTPMaxIdlePerHost),
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("Failed to start server", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Fatal("Server forced to shutdown", zap.Error(err))
	}

	logger.Info("Server exited gracefully")
}

func getDBPoolStats() map[string]interface{} {
	if database.Pool == nil {
		return nil
	}
	stats := database.Pool.Stat()
	return map[string]interface{}{
		"totalConns":    stats.TotalConns(),
		"idleConns":     stats.IdleConns(),
		"acquiredConns": stats.AcquiredConns(),
		"newConnsCount": stats.NewConnsCount(),
		"maxConns":      stats.MaxConns(),
	}
}

func initLogger() *zap.Logger {
	config := zap.Config{
		Level:       zap.NewAtomicLevelAt(zap.InfoLevel),
		Development: false,
		Sampling: &zap.SamplingConfig{
			Initial:    100,
			Thereafter: 100,
		},
		Encoding: "json",
		EncoderConfig: zapcore.EncoderConfig{
			TimeKey:        "time",
			LevelKey:       "level",
			NameKey:        "logger",
			CallerKey:      "caller",
			FunctionKey:    zapcore.OmitKey,
			MessageKey:     "message",
			StacktraceKey:  "stacktrace",
			LineEnding:     zapcore.DefaultLineEnding,
			EncodeLevel:    zapcore.LowercaseLevelEncoder,
			EncodeTime:     zapcore.ISO8601TimeEncoder,
			EncodeDuration: zapcore.SecondsDurationEncoder,
			EncodeCaller:   zapcore.ShortCallerEncoder,
		},
		OutputPaths:      []string{"stdout"},
		ErrorOutputPaths: []string{"stderr"},
	}

	logger, err := config.Build()
	if err != nil {
		panic(err)
	}
	return logger
}
