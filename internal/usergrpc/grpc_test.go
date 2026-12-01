package usergrpc

import (
	"context"
	"errors"
	"net"
	"testing"

	userv1 "kvmm/api/gen/user/v1"
	"kvmm/internal/domain"
	"kvmm/internal/repository"

	"google.golang.org/grpc"
)

type testProfileReader struct{}

func (testProfileReader) SearchByUUID(_ context.Context, uid string) (domain.Profile, error) {
	if uid == "missing" {
		return domain.Profile{}, repository.ErrProfileNotFound
	}
	if uid == "failure" {
		return domain.Profile{}, errors.New("database failure")
	}
	name, surname, patronymic := "Ada", "Lovelace", "Byron"
	return domain.Profile{ID: 42, UID: uid, Nickname: "ada", ProfileName: &name, Surname: &surname, Patronymic: &patronymic}, nil
}
func (testProfileReader) ReadProfilesByIDs(_ context.Context, ids []int64) ([]domain.Profile, error) {
	if len(ids) == 1 && ids[0] == 99 {
		return nil, errors.New("database failure")
	}
	name := "Ada"
	return []domain.Profile{{ID: 42, UID: "550e8400-e29b-41d4-a716-446655440000", Nickname: "ada", ProfileName: &name, AvatarURLs: []string{"/avatar.png"}}}, nil
}

func TestClientAndServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	userv1.RegisterUserServiceServer(server, NewServer(testProfileReader{}))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Stop(); _ = listener.Close() })
	client, err := Dial(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if id, err := client.GetProfileIDByUID(context.Background(), "known"); err != nil || id != 42 {
		t.Fatalf("GetProfileIDByUID() = %d, %v", id, err)
	}
	if _, err := client.GetProfileIDByUID(context.Background(), "missing"); !errors.Is(err, repository.ErrProfileNotFound) {
		t.Fatalf("missing error = %v", err)
	}
	if _, err := client.GetProfileIDByUID(context.Background(), "failure"); err == nil {
		t.Fatal("internal failure must return error")
	}
	if items, err := client.GetProfilesByIDs(context.Background(), nil); err != nil || len(items) != 0 {
		t.Fatalf("GetProfilesByIDs(empty) = %+v, %v", items, err)
	}
	items, err := client.GetProfilesByIDs(context.Background(), []int64{42})
	if err != nil || len(items) != 1 || items[0].ProfileName == nil || items[0].AvatarURLs[0] != "/avatar.png" {
		t.Fatalf("GetProfilesByIDs() = %+v, %v", items, err)
	}
	if _, err := client.GetProfilesByIDs(context.Background(), []int64{99}); err == nil {
		t.Fatal("GetProfilesByIDs failure must return error")
	}
	if value(nil) != "" {
		t.Fatal("value(nil) must be empty")
	}
}
