package mailer

import (
	"errors"
	"testing"
	"time"
)

func TestReserveAuthCodeAndValidation(t *testing.T) {
	m := New()
	if !m.ReserveAuthCode(" USER@Example.com ") || m.ReserveAuthCode("user@example.com") {
		t.Fatal("ReserveAuthCode() did not normalize address or apply cooldown")
	}
	m.lastSent["expired@example.com"] = time.Now().Add(-emailCooldown)
	if !m.ReserveAuthCode("expired@example.com") {
		t.Fatal("expired reservation must be allowed")
	}
	if err := m.SendAuthCode("user@example.com", "123456"); !errors.Is(err, ErrCooldown) {
		t.Fatalf("SendAuthCode(cooldown) = %v", err)
	}
	if err := New().SendAuthCode("user@example.com", "123456"); err == nil {
		t.Fatal("SendAuthCode(missing SMTP) must return error")
	}
}
