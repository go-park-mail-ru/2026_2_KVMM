package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"kvmm/internal/logging"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/tracelog"
	"go.uber.org/zap"
)

// NewPool создаёт и проверяет пул соединений с PostgreSQL
func NewPool(ctx context.Context, databaseURL string, logger *zap.Logger, debug bool) (*Pool, error) {
	if strings.TrimSpace(databaseURL) == "" {
		return nil, errors.New("database URL is required")
	}

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	maxConns := int64(4)
	if value := os.Getenv("POSTGRES_POOL_MAX_CONNS"); value != "" {
		maxConns, err = strconv.ParseInt(value, 10, 32)
		if err != nil || maxConns < 1 {
			return nil, fmt.Errorf("POSTGRES_POOL_MAX_CONNS must be a positive integer")
		}
	}
	config.MaxConns = int32(maxConns)
	wait := 2 * time.Second
	if value := os.Getenv("POSTGRES_POOL_ACQUIRE_TIMEOUT"); value != "" {
		wait, err = time.ParseDuration(value)
		if err != nil || wait <= 0 {
			return nil, errors.New("POSTGRES_POOL_ACQUIRE_TIMEOUT must be a positive duration")
		}
	}
	if logger != nil {
		logLevel := tracelog.LogLevelError
		if debug {
			logLevel = tracelog.LogLevelTrace
		}
		config.ConnConfig.Tracer = &tracelog.TraceLog{
			Logger:   newPGXLogger(logger),
			LogLevel: logLevel,
		}
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Pool{Pool: pool, acquireTimeout: wait}, nil
}

// Pool ограничивает ожидание соединения, сохраняя исходный контекст выполнения SQL.
type Pool struct {
	*pgxpool.Pool
	acquireTimeout time.Duration
}

func (p *Pool) acquire(ctx context.Context) (*pgxpool.Conn, error) {
	waitCtx, cancel := context.WithTimeout(ctx, p.acquireTimeout)
	defer cancel()
	return p.Pool.Acquire(waitCtx)
}

func (p *Pool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	conn, err := p.acquire(ctx)
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	defer conn.Release()
	return conn.Exec(ctx, sql, args...)
}

func (p *Pool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	conn, err := p.acquire(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		conn.Release()
		return nil, err
	}
	return &pooledRows{Rows: rows, conn: conn}, nil
}

type pooledRows struct {
	pgx.Rows
	conn *pgxpool.Conn
}

func (r *pooledRows) Close() {
	r.Rows.Close()
	if r.conn != nil {
		r.conn.Release()
		r.conn = nil
	}
}
func (r *pooledRows) Next() bool {
	ok := r.Rows.Next()
	if !ok {
		r.Close()
	}
	return ok
}

func (p *Pool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	conn, err := p.acquire(ctx)
	if err != nil {
		return failedRow{err}
	}
	return &pooledRow{Row: conn.QueryRow(ctx, sql, args...), conn: conn}
}

type failedRow struct{ err error }

func (r failedRow) Scan(...any) error { return r.err }

type pooledRow struct {
	pgx.Row
	conn *pgxpool.Conn
}

func (r *pooledRow) Scan(dest ...any) error { defer r.conn.Release(); return r.Row.Scan(dest...) }

func (p *Pool) Begin(ctx context.Context) (pgx.Tx, error) {
	conn, err := p.acquire(ctx)
	if err != nil {
		return nil, err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		conn.Release()
		return nil, err
	}
	return &pooledTx{Tx: tx, conn: conn}, nil
}

type pooledTx struct {
	pgx.Tx
	conn *pgxpool.Conn
}

func (t *pooledTx) release() {
	if t.conn != nil {
		t.conn.Release()
		t.conn = nil
	}
}
func (t *pooledTx) Commit(ctx context.Context) error {
	err := t.Tx.Commit(ctx)
	t.release()
	return err
}
func (t *pooledTx) Rollback(ctx context.Context) error {
	err := t.Tx.Rollback(ctx)
	t.release()
	return err
}

func newPGXLogger(logger *zap.Logger) tracelog.Logger {
	return tracelog.LoggerFunc(func(ctx context.Context, level tracelog.LogLevel, message string, data map[string]any) {
		fields := []zap.Field{zap.String("component", "postgres"), zap.String("operation", message)}
		if requestID := logging.RequestID(ctx); requestID != "" {
			fields = append(fields, zap.String("request_id", requestID))
		}
		if elapsed, ok := data["time"].(time.Duration); ok {
			fields = append(fields, zap.Duration("duration", elapsed))
		}
		if err, ok := data["err"].(error); ok {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr != nil {
				fields = append(fields, zap.String("sqlstate", pgErr.Code))
			}
		}

		switch level {
		case tracelog.LogLevelTrace, tracelog.LogLevelDebug:
			logger.Debug("PostgreSQL operation", fields...)
		case tracelog.LogLevelInfo:
			logger.Info("PostgreSQL operation", fields...)
		case tracelog.LogLevelWarn:
			logger.Warn("PostgreSQL operation", fields...)
		default:
			logger.Error("PostgreSQL operation", fields...)
		}
	})
}
