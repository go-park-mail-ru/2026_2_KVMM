package authgrpc

import (
	"context"
	"errors"
	"net"
	"testing"

	authv1 "kvmm/api/gen/auth/v1"
	"kvmm/internal/repository"

	"google.golang.org/grpc"
)

type testSessions struct{}

func (testSessions) Read(token string) (int64, string, error) {
	if token == "missing" {
		return 0, "", repository.ErrSessionNotFound
	}
	return 17, "csrf", nil
}
func (testSessions) ValidateCSRF(_, csrf string) error {
	if csrf == "csrf" {
		return nil
	}
	if csrf == "invalid" {
		return repository.ErrInvalidCSRF
	}
	return errors.New("storage unavailable")
}

func TestClientAndServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	authv1.RegisterSessionServiceServer(server, NewServer(testSessions{}))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Stop(); _ = listener.Close() })

	client, err := Dial(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	userID, csrf, err := client.Read("active")
	if err != nil || userID != 17 || csrf != "csrf" {
		t.Fatalf("Read() = (%d, %q, %v)", userID, csrf, err)
	}
	if _, _, err := client.Read("missing"); !errors.Is(err, repository.ErrSessionNotFound) {
		t.Fatalf("Read(missing) error = %v", err)
	}
	if err := client.ValidateCSRF("active", "csrf"); err != nil {
		t.Fatalf("ValidateCSRF(valid) = %v", err)
	}
	if err := client.ValidateCSRF("active", "invalid"); !errors.Is(err, repository.ErrInvalidCSRF) {
		t.Fatalf("ValidateCSRF(invalid) = %v", err)
	}
	if err := client.ValidateCSRF("active", "failure"); err == nil {
		t.Fatal("ValidateCSRF(internal failure) must return error")
	}

	_, err = NewServer(testSessions{}).ReadSession(context.Background(), &authv1.ReadSessionRequest{Token: "missing"})
	if err == nil {
		t.Fatal("ReadSession(missing) must return an RPC error")
	}
}
