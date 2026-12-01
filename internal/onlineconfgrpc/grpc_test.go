package onlineconfgrpc

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"

	onlineconfv1 "kvmm/api/gen/onlineconf/v1"
	"kvmm/internal/domain"
	onlineconfusecase "kvmm/internal/usecase/onlineconf"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type testSnapshotReader struct{ err error }

func (r testSnapshotReader) Snapshot(_ context.Context, scope domain.OnlineConfScope) (domain.OnlineConfSnapshot, error) {
	if r.err != nil {
		return domain.OnlineConfSnapshot{}, r.err
	}
	return domain.OnlineConfSnapshot{
		Scope:   scope,
		Configs: map[string]json.RawMessage{"z": json.RawMessage(`3`), "a": json.RawMessage(`{"value":1}`)},
		Flags:   map[string]domain.OnlineConfFlagSnapshot{"likes": {Rollout: 25, IncludeIDs: []int64{7}, ExcludeIDs: []int64{8}}},
	}, nil
}

func TestClientAndServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	onlineconfv1.RegisterOnlineConfServiceServer(server, NewServer(testSnapshotReader{}, "token"))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Stop(); _ = listener.Close() })
	client, err := Dial(listener.Addr().String(), "token")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	snapshot, err := client.Snapshot(context.Background(), domain.OnlineConfScopePosts)
	if err != nil || snapshot.Scope != domain.OnlineConfScopePosts || string(snapshot.Configs["a"]) != `{"value":1}` || snapshot.Flags["likes"].Rollout != 25 {
		t.Fatalf("Snapshot() = %+v, %v", snapshot, err)
	}

	direct := NewServer(testSnapshotReader{}, "token")
	if _, err := direct.GetSnapshot(context.Background(), &onlineconfv1.GetSnapshotRequest{Scope: "posts"}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("GetSnapshot(no token) error = %v", err)
	}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(internalTokenHeader, "token"))
	response, err := direct.GetSnapshot(ctx, &onlineconfv1.GetSnapshotRequest{Scope: "posts"})
	if err != nil || len(response.Configs) != 2 || response.Configs[0].Name != "a" || response.Flags[0].Name != "likes" {
		t.Fatalf("GetSnapshot() = %+v, %v", response, err)
	}
	invalid := NewServer(testSnapshotReader{err: onlineconfusecase.ErrInvalidEntry}, "token")
	if _, err := invalid.GetSnapshot(ctx, &onlineconfv1.GetSnapshotRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("GetSnapshot(invalid) error = %v", err)
	}
	failure := NewServer(testSnapshotReader{err: errors.New("database failure")}, "token")
	if _, err := failure.GetSnapshot(ctx, &onlineconfv1.GetSnapshotRequest{}); status.Code(err) != codes.Internal {
		t.Fatalf("GetSnapshot(failure) error = %v", err)
	}
	if NewServer(testSnapshotReader{}, "").validToken(ctx) {
		t.Fatal("empty internal token must never authenticate")
	}
}
