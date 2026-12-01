package communitygrpc

import (
	"context"
	"errors"
	"net"
	"testing"

	communityv1 "kvmm/api/gen/community/v1"
	"kvmm/internal/domain"
	"kvmm/internal/repository"

	"google.golang.org/grpc"
)

type testCommunityReader struct{}

func (testCommunityReader) CommunityIDByUID(_ context.Context, uid string) (int64, error) {
	if uid == "missing" {
		return 0, repository.ErrCommunityNotFound
	}
	return 11, nil
}
func (testCommunityReader) AuthorizePostWrite(_ context.Context, profileID int64, uid string) (int64, string, error) {
	if profileID == 0 {
		return 0, "", repository.ErrCommunityForbidden
	}
	if uid == "failure" {
		return 0, "", errors.New("database failure")
	}
	return 11, "Go", nil
}
func (testCommunityReader) ReadByIDs(_ context.Context, ids []int64) ([]domain.Community, error) {
	if len(ids) == 1 && ids[0] == 99 {
		return nil, errors.New("database failure")
	}
	avatar := "/avatar.png"
	return []domain.Community{{ID: 11, UID: "550e8400-e29b-41d4-a716-446655440000", Name: "Go", AvatarURL: &avatar}}, nil
}

func TestClientAndServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	communityv1.RegisterCommunityServiceServer(server, NewServer(testCommunityReader{}))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Stop(); _ = listener.Close() })
	client, err := Dial(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	if id, err := client.CommunityIDByUID(context.Background(), "known"); err != nil || id != 11 {
		t.Fatalf("CommunityIDByUID() = %d, %v", id, err)
	}
	if _, err := client.CommunityIDByUID(context.Background(), "missing"); !errors.Is(err, repository.ErrCommunityNotFound) {
		t.Fatalf("missing error = %v", err)
	}
	if id, name, err := client.AuthorizePostWrite(context.Background(), 1, "known"); err != nil || id != 11 || name != "Go" {
		t.Fatalf("AuthorizePostWrite() = %d, %q, %v", id, name, err)
	}
	if _, _, err := client.AuthorizePostWrite(context.Background(), 0, "known"); !errors.Is(err, repository.ErrCommunityForbidden) {
		t.Fatalf("forbidden error = %v", err)
	}
	if _, _, err := client.AuthorizePostWrite(context.Background(), 1, "failure"); err == nil {
		t.Fatal("internal failure must return error")
	}
	if items, err := client.GetCommunitiesByIDs(context.Background(), nil); err != nil || len(items) != 0 {
		t.Fatalf("GetCommunitiesByIDs(empty) = %+v, %v", items, err)
	}
	items, err := client.GetCommunitiesByIDs(context.Background(), []int64{11})
	if err != nil || len(items) != 1 || items[0].AvatarURL == nil || *items[0].AvatarURL != "/avatar.png" {
		t.Fatalf("GetCommunitiesByIDs() = %+v, %v", items, err)
	}
	if _, err := client.GetCommunitiesByIDs(context.Background(), []int64{99}); err == nil {
		t.Fatal("GetCommunitiesByIDs failure must return error")
	}
}
