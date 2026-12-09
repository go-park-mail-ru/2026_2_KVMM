package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"kvmm/internal/logging"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/tracelog"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestPGXLoggerOnlyIncludesDiagnosticFields(t *testing.T) {
	core, observed := observer.New(zap.DebugLevel)
	logger := newPGXLogger(zap.New(core))
	ctx := logging.WithRequestID(context.Background(), "request-123")
	secret := "private-email-and-password-hash"
	logger.Log(ctx, tracelog.LogLevelError, "Query", map[string]any{
		"sql":  "INSERT INTO profile VALUES ('" + secret + "')",
		"args": []any{secret},
		"err": fmt.Errorf("wrapped: %w", &pgconn.PgError{
			Code: "23505", Message: secret, Detail: secret,
		}),
		"time": 25 * time.Millisecond,
		"host": secret,
	})
	entries := observed.All()
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	entry := entries[0]
	fields := entry.ContextMap()
	if entry.Level != zap.ErrorLevel || fields["component"] != "postgres" || fields["operation"] != "Query" ||
		fields["request_id"] != "request-123" || fields["duration"] != 25*time.Millisecond || fields["sqlstate"] != "23505" {
		t.Fatalf("unexpected log entry: %+v", entry)
	}
	if len(fields) != 5 || strings.Contains(fmt.Sprint(entry), secret) {
		t.Fatalf("unexpected or sensitive log fields: %+v", fields)
	}
}

func TestPGXLoggerOmitsUntrustedErrors(t *testing.T) {
	core, observed := observer.New(zap.DebugLevel)
	newPGXLogger(zap.New(core)).Log(context.Background(), tracelog.LogLevelDebug, "Connect", map[string]any{
		"err": fmt.Errorf("password=private-value"), "args": []string{"private-value"},
	})
	entries := observed.All()
	if len(entries) != 1 || entries[0].Level != zap.DebugLevel || len(entries[0].ContextMap()) != 2 ||
		strings.Contains(fmt.Sprint(entries[0]), "private-value") {
		t.Fatalf("unexpected log entries: %+v", entries)
	}
}
