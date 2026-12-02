package logging

import (
	"context"
	"testing"

	"go.uber.org/zap"
)

func TestRequestIDsAndLogger(t *testing.T) {
	if id := NewRequestID(); len(id) != 32 {
		t.Fatalf("NewRequestID() = %q", id)
	}
	if RequestID(nil) != "" || RequestID(context.Background()) != "" {
		t.Fatal("RequestID() must be empty without value")
	}
	ctx := WithRequestID(context.Background(), "request-1")
	if RequestID(ctx) != "request-1" || LoggerWithContext(ctx) == nil {
		t.Fatal("request context was not preserved")
	}
	previous := Logger()
	SetDefault(zap.NewNop())
	t.Cleanup(func() { SetDefault(previous) })
	SetDefault(nil)
	if Logger() == nil {
		t.Fatal("SetDefault(nil) must keep logger")
	}
	LogUseCaseError("profile", "read", nil)
	LogUseCaseError("profile", "read", context.Canceled)
	LogUseCaseErrorContext(ctx, "profile", "read", context.Canceled)
	if _, debug, err := New("debug"); err != nil || !debug {
		t.Fatalf("New(debug) = %t, %v", debug, err)
	}
	if _, debug, err := New("production"); err != nil || debug {
		t.Fatalf("New(production) = %t, %v", debug, err)
	}
	if _, _, err := New("unknown"); err == nil {
		t.Fatal("New(unknown) must return error")
	}
}
