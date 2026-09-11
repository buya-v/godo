package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

// Pool represents a database connection pool
type Pool struct {
	pool     *pgxpool.Pool
	readPool *pgxpool.Pool // Optional read replica
	config   *Config
	ctx      context.Context
}

// Config holds database pool configuration
type Config struct {
	Host            string
	Port            int
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxConnections  int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ReadReplica     *Config
	LogQueries      bool // Log all SQL queries (debug mode)
	// QueryObserver, when set, is called with the SQL text of every statement
	// the pool executes. It is a test seam for asserting query counts (for
	// example, that a batched read does not issue one query per record);
	// production leaves it nil.
	QueryObserver      func(sql string)
	SlowQueryThreshold time.Duration // Log queries slower than this
}

// NewPool creates a new database connection pool
func NewPool(ctx context.Context, config *Config) (*Pool, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		config.Host, config.Port, config.User, config.Password, config.Name, config.SSLMode,
	)

	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to parse DSN: %w", err)
	}

	// Configure pool
	poolConfig.MaxConns = int32(config.MaxConnections)
	poolConfig.MaxConnIdleTime = config.ConnMaxLifetime
	poolConfig.HealthCheckPeriod = 1 * time.Minute
	poolConfig.MaxConnLifetime = config.ConnMaxLifetime

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	// Test connection
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	log.Info().
		Str("host", config.Host).
		Int("port", config.Port).
		Str("database", config.Name).
		Msg("Database connection pool created")

	dbPool := &Pool{
		pool:   pool,
		config: config,
		ctx:    ctx,
	}

	// Setup read replica if configured
	if config.ReadReplica != nil {
		readDSN := fmt.Sprintf(
			"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
			config.ReadReplica.Host, config.ReadReplica.Port,
			config.ReadReplica.User, config.ReadReplica.Password,
			config.ReadReplica.Name, config.ReadReplica.SSLMode,
		)

		readPoolConfig, err := pgxpool.ParseConfig(readDSN)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to parse read replica DSN, continuing without read replica")
		} else {
			readPoolConfig.MaxConns = int32(config.ReadReplica.MaxConnections)
			readPoolConfig.MaxConnIdleTime = config.ReadReplica.ConnMaxLifetime
			readPoolConfig.HealthCheckPeriod = 1 * time.Minute

			readPool, err := pgxpool.NewWithConfig(ctx, readPoolConfig)
			if err != nil {
				log.Warn().Err(err).Msg("Failed to create read replica pool, continuing without read replica")
			} else {
				if err := readPool.Ping(ctx); err != nil {
					log.Warn().Err(err).Msg("Failed to ping read replica, continuing without read replica")
				} else {
					dbPool.readPool = readPool
					log.Info().Msg("Read replica connection pool created")
				}
			}
		}
	}

	return dbPool, nil
}

// Get returns a connection from the pool
func (p *Pool) Get(ctx context.Context) (*pgxpool.Conn, error) {
	return p.pool.Acquire(ctx)
}

// GetRead returns a connection from the read replica pool if available, otherwise from the main pool
func (p *Pool) GetRead(ctx context.Context) (*pgxpool.Conn, error) {
	if p.readPool != nil {
		return p.readPool.Acquire(ctx)
	}
	return p.pool.Acquire(ctx)
}

// Exec executes a query on the main pool
func (p *Pool) Exec(ctx context.Context, sql string, arguments ...interface{}) (pgconn.CommandTag, error) {
	start := time.Now()
	result, err := p.pool.Exec(ctx, sql, arguments...)
	p.logQuery("EXEC", sql, arguments, time.Since(start), err)
	return result, err
}

// Query executes a query on the read pool if available
func (p *Pool) Query(ctx context.Context, sql string, arguments ...interface{}) (pgx.Rows, error) {
	start := time.Now()
	var rows pgx.Rows
	var err error
	if p.readPool != nil {
		rows, err = p.readPool.Query(ctx, sql, arguments...)
	} else {
		rows, err = p.pool.Query(ctx, sql, arguments...)
	}
	p.logQuery("QUERY", sql, arguments, time.Since(start), err)
	return rows, err
}

// QueryRow executes a query that returns a single row
func (p *Pool) QueryRow(ctx context.Context, sql string, arguments ...interface{}) pgx.Row {
	start := time.Now()
	var row pgx.Row
	if p.readPool != nil {
		row = p.readPool.QueryRow(ctx, sql, arguments...)
	} else {
		row = p.pool.QueryRow(ctx, sql, arguments...)
	}
	p.logQuery("QUERY_ROW", sql, arguments, time.Since(start), nil)
	return row
}

// logQuery logs SQL queries based on configuration
func (p *Pool) logQuery(operation, sql string, args []interface{}, duration time.Duration, err error) {
	if p.config.QueryObserver != nil {
		p.config.QueryObserver(sql)
	}
	// Always log if query logging is enabled
	if p.config.LogQueries {
		event := log.Debug().
			Str("operation", operation).
			Str("sql", sql).
			Interface("args", args).
			Dur("duration", duration)
		if err != nil {
			event.Err(err)
		}
		event.Msg("SQL query executed")
		return
	}

	// Log slow queries if threshold is set
	if p.config.SlowQueryThreshold > 0 && duration > p.config.SlowQueryThreshold {
		log.Warn().
			Str("operation", operation).
			Str("sql", sql).
			Interface("args", args).
			Dur("duration", duration).
			Dur("threshold", p.config.SlowQueryThreshold).
			Msg("Slow SQL query detected")
	}
}

// Begin starts a transaction
func (p *Pool) Begin(ctx context.Context) (pgx.Tx, error) {
	return p.pool.Begin(ctx)
}

// Close closes the connection pool
func (p *Pool) Close() {
	p.pool.Close()
	if p.readPool != nil {
		p.readPool.Close()
	}
	log.Info().Msg("Database connection pools closed")
}

// Stats returns pool statistics
func (p *Pool) Stats() *pgxpool.Stat {
	return p.pool.Stat()
}

// HealthCheck checks if the database is healthy
func (p *Pool) HealthCheck(ctx context.Context) error {
	return p.pool.Ping(ctx)
}
