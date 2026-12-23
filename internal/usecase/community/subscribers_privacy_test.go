package community

import (
	"context"
	"testing"

	"kvmm/internal/domain"
	communitymock "kvmm/internal/mocks/community"
)

type visibleSubscriberReader struct {
	*communitymock.MocksubscriberProfileReader
	viewer  int64
	preview string
}

func (r *visibleSubscriberReader) GetVisibleProfilesByIDs(_ context.Context, ids []int64, viewer int64, preview string) ([]domain.VisibleProfile, error) {
	r.viewer, r.preview = viewer, preview
	return []domain.VisibleProfile{{Profile: domain.Profile{ID: ids[0], UID: "uid", Nickname: "nick"}}}, nil
}
func TestSubscribersPassesViewerToProfileService(t *testing.T) {
	ctx := context.Background()
	uc, communities, profiles, _, sessions := newUseCase(t)
	reader := &visibleSubscriberReader{MocksubscriberProfileReader: profiles}
	uc.profiles = reader
	communities.EXPECT().CommunityIDByUID(ctx, "community").Return(int64(3), nil)
	communities.EXPECT().ListSubscriberIDs(ctx, int64(3), "", 10).Return([]int64{2}, "", false, nil)
	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	page, err := uc.Subscribers(ctx, "community", "", 10, "session", "friend")
	if err != nil || reader.viewer != 7 || reader.preview != "friend" || len(page.Profiles) != 1 {
		t.Fatalf("page=%+v reader=%+v error=%v", page, reader, err)
	}
}
