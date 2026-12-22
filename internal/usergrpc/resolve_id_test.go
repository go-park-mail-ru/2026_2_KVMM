package usergrpc

import (
	"context"
	"google.golang.org/grpc"
	"kvmm/internal/domain"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	userv1 "kvmm/api/gen/user/v1"
)

func TestResolveProfileID(t *testing.T) {
	server := NewServer(testProfileReader{})
	response, err := server.ResolveProfileID(context.Background(), &userv1.ResolveProfileIDRequest{Uid: "known"})
	if err != nil || response.GetProfileId() != 42 {
		t.Fatalf("ResolveProfileID = %v, %v", response, err)
	}
	for uid, want := range map[string]codes.Code{"missing": codes.NotFound, "failure": codes.Internal} {
		_, err := server.ResolveProfileID(context.Background(), &userv1.ResolveProfileIDRequest{Uid: uid})
		if status.Code(err) != want {
			t.Fatalf("uid %s: got %v, want %v", uid, err, want)
		}
	}
}

type legacyUserClient struct{ userv1.UserServiceClient }

func (legacyUserClient) ResolveProfileID(context.Context, *userv1.ResolveProfileIDRequest, ...grpc.CallOption) (*userv1.ResolveProfileIDResponse, error) {
	return nil, status.Error(codes.Unimplemented, "old server")
}
func (legacyUserClient) GetProfileByUID(_ context.Context, req *userv1.GetProfileByUIDRequest, _ ...grpc.CallOption) (*userv1.GetProfileByUIDResponse, error) {
	if req.GetUid() == "missing" {
		return nil, status.Error(codes.NotFound, "missing")
	}
	return &userv1.GetProfileByUIDResponse{ProfileId: 42}, nil
}
func TestResolveProfileIDLegacyServer(t *testing.T) {
	client := &Client{client: legacyUserClient{}}
	if _, err := client.GetProfileIDByUID(context.Background(), "known"); status.Code(err) != codes.Unimplemented {
		t.Fatalf("legacy error = %v", err)
	}
}

type visibleProfileReader struct {
	testProfileReader
	viewer  int64
	preview string
}

func (r *visibleProfileReader) ReadVisibleProfilesByIDs(_ context.Context, ids []int64, viewer int64, preview string) ([]domain.VisibleProfile, error) {
	r.viewer, r.preview = viewer, preview
	name := "allowed"
	return []domain.VisibleProfile{{Profile: domain.Profile{ID: ids[0], UID: "uid", Nickname: "nick", ProfileName: &name}, InteractionDisabled: true}}, nil
}
func TestVisibleProfilesViewer(t *testing.T) {
	reader := &visibleProfileReader{}
	response, err := NewServer(reader).GetVisibleProfilesByID(context.Background(), &userv1.GetVisibleProfilesByIDRequest{ProfileIds: []int64{12}, ViewerId: 7, Preview: "friend"})
	if err != nil || reader.viewer != 7 || reader.preview != "friend" || len(response.GetProfiles()) != 1 || !response.GetProfiles()[0].GetInteractionDisabled() {
		t.Fatalf("response %v, error %v, reader %+v", response, err, reader)
	}
	_, err = NewServer(testProfileReader{}).GetVisibleProfilesByID(context.Background(), &userv1.GetVisibleProfilesByIDRequest{})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("missing privacy reader: %v", err)
	}
}
