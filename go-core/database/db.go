package database

import (
	"context"
	"fmt"
	"time"

	"customs-go-core/config"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

var Pool *pgxpool.Pool

func Init(cfg *config.Config, logger *zap.Logger) error {
	connStr := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable connect_timeout=%d",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName,
		int(cfg.DBConnTimeout.Seconds()))

	poolConfig, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		return fmt.Errorf("failed to parse pool config: %w", err)
	}

	poolConfig.MaxConns = cfg.DBMaxConns
	poolConfig.MinConns = cfg.DBMinConns
	poolConfig.MaxConnLifetime = cfg.DBMaxConnLifetime
	poolConfig.MaxConnIdleTime = cfg.DBMaxConnIdleTime
	poolConfig.HealthCheckPeriod = 1 * time.Minute

	Pool, err = pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		return fmt.Errorf("failed to create connection pool: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.DBConnTimeout)
	defer cancel()

	if err := Pool.Ping(ctx); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	logger.Info("Database connection pool initialized successfully",
		zap.Int32("maxConns", poolConfig.MaxConns),
		zap.Int32("minConns", poolConfig.MinConns),
		zap.Duration("connTimeout", cfg.DBConnTimeout),
	)
	return nil
}

func AcquireWithTimeout(ctx context.Context, timeout time.Duration) (*pgxpool.Conn, error) {
	ctxWithTimeout, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return Pool.Acquire(ctxWithTimeout)
}

func Close() {
	if Pool != nil {
		Pool.Close()
	}
}

