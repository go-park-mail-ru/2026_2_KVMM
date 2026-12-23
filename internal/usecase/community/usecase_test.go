package community

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"kvmm/internal/domain"
	communitymock "kvmm/internal/mocks/community"
	sessionmock "kvmm/internal/mocks/session"
	sessionusecase "kvmm/internal/usecase/session"
)

func newUseCase(t *testing.T) (*CommunityUseCase, *communitymock.MockcommunityRepository, *communitymock.MocksubscriberProfileReader, *communitymock.MockcommunityTopicRepository, *sessionmock.MockSessionReader) {
	t.Helper()
	ctrl := gomock.NewController(t)
	communities := communitymock.NewMockcommunityRepository(ctrl)
	profiles := communitymock.NewMocksubscriberProfileReader(ctrl)
	topics := communitymock.NewMockcommunityTopicRepository(ctrl)
	sessions := sessionmock.NewMockSessionReader(ctrl)
	useCase := NewCommunityUseCase(communities, sessionusecase.New(sessions), profiles)
	useCase.SetTopicsRepository(topics)
	return useCase, communities, profiles, topics, sessions
}

func authorize(sessions *sessionmock.MockSessionReader, token, csrf string, id int64) {
	sessions.EXPECT().Read(token).Return(id, csrf, nil)
	sessions.EXPECT().ValidateCSRF(token, csrf).Return(nil)
}

func TestCommunityUseCaseCreateAndUpdate(t *testing.T) {
	ctx := context.Background()
	useCase, communities, _, _, sessions := newUseCase(t)
	authorize(sessions, "session", "csrf", 7)
	communities.EXPECT().Create(ctx, int64(7), domain.CreateCommunityRequest{Name: "Go", Bio: "Описание"}).Return(domain.Community{UID: "community"}, nil)
	index := &failingIndex{}
	useCase.SetSearchIndex(index)
	community, err := useCase.Create(ctx, "session", "csrf", domain.CreateCommunityRequest{Name: "  Go ", Bio: " Описание "})
	if index.uid != "community" {
		t.Fatal("missing index update")
	}
	if err != nil || community.UID != "community" {
		t.Fatalf("Create() = %+v, %v", community, err)
	}

	name, bio := "  New name ", "  New bio "
	authorize(sessions, "session", "csrf", 7)
	communities.EXPECT().Update(ctx, int64(7), "community", gomock.Any()).DoAndReturn(func(_ context.Context, _ int64, _ string, request domain.UpdateCommunityRequest) (domain.Community, error) {
		if request.Name == nil || *request.Name != "New name" || request.Bio == nil || *request.Bio != "New bio" {
			t.Fatalf("Update() normalized request = %+v", request)
		}
		return domain.Community{UID: "community", Name: *request.Name}, nil
	})
	updated, err := useCase.Update(ctx, "session", "csrf", "community", domain.UpdateCommunityRequest{Name: &name, Bio: &bio})
	if err != nil || updated.Name != "New name" {
		t.Fatalf("Update() = %+v, %v", updated, err)
	}

	if _, err := useCase.Create(ctx, "", "", domain.CreateCommunityRequest{Name: "x"}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("Create(unauthorized) error = %v", err)
	}
	authorize(sessions, "session", "csrf", 7)
	if _, err := useCase.Update(ctx, "session", "csrf", "community", domain.UpdateCommunityRequest{}); !errors.Is(err, ErrInvalidCommunity) {
		t.Fatalf("Update(empty) error = %v", err)
	}
}

func TestCommunityUseCaseReadRolesAndMembership(t *testing.T) {
	ctx := context.Background()
	useCase, communities, _, _, sessions := newUseCase(t)
	communities.EXPECT().Read(ctx, "community").Return(domain.Community{UID: "community"}, nil).Times(2)
	sessions.EXPECT().Read("owner").Return(int64(7), "csrf", nil)
	communities.EXPECT().MembershipRole(ctx, "community", int64(7)).Return("owner", nil)
	owner, err := useCase.Read(ctx, "community", "owner")
	if err != nil || !owner.IsSubscribed || !owner.CanEdit || !owner.CanModeratePosts || !owner.CanDelete {
		t.Fatalf("Read(owner) = %+v, %v", owner, err)
	}
	sessions.EXPECT().Read("admin").Return(int64(8), "csrf", nil)
	communities.EXPECT().MembershipRole(ctx, "community", int64(8)).Return("admin", nil)
	admin, err := useCase.Read(ctx, "community", "admin")
	if err != nil || admin.CanEdit || !admin.CanModeratePosts || admin.CanDelete {
		t.Fatalf("Read(admin) = %+v, %v", admin, err)
	}

	sessions.EXPECT().Read("member").Return(int64(9), "csrf", nil).Times(2)
	communities.EXPECT().MembershipRole(ctx, "community", int64(9)).Return("member", nil)
	communities.EXPECT().ListMembers(ctx, "community", int64(9), "nick", "", 10).Return(domain.CommunityMembersPage{}, nil)
	if _, err := useCase.ListMembers(ctx, "member", "community", "nick", "", 10); err != nil {
		t.Fatalf("ListMembers() error = %v", err)
	}
	communities.EXPECT().MembershipRole(ctx, "community", int64(9)).Return("", nil)
	if _, err := useCase.ListMembers(ctx, "member", "community", "", "", 10); !errors.Is(err, ErrCommunityForbidden) {
		t.Fatalf("ListMembers(non-member) error = %v", err)
	}
}

func TestCommunityUseCaseSubscribersTopicsAndActions(t *testing.T) {
	ctx := context.Background()
	useCase, communities, profiles, topics, sessions := newUseCase(t)
	communities.EXPECT().CommunityIDByUID(ctx, "community").Return(int64(3), nil)
	communities.EXPECT().ListSubscriberIDs(ctx, int64(3), "", 10).Return([]int64{2, 1}, "one", true, nil)
	avatar := "/avatar.png"
	profiles.EXPECT().GetVisibleProfilesByIDs(ctx, []int64{2, 1}, int64(0), "").Return([]domain.VisibleProfile{{Profile: domain.Profile{ID: 1, UID: "one", Nickname: "one"}}, {Profile: domain.Profile{ID: 2, UID: "two", Nickname: "two", AvatarURLs: []string{avatar}}}}, nil)
	subscribers, err := useCase.Subscribers(ctx, "community", "", 10)
	if err != nil || len(subscribers.Profiles) != 2 || subscribers.Profiles[0].UID != "two" || subscribers.Profiles[0].AvatarURL == nil {
		t.Fatalf("Subscribers() = %+v, %v", subscribers, err)
	}

	topics.EXPECT().List(ctx, "community").Return(domain.CommunityTopicsResponse{}, nil)
	if _, err := useCase.Topics(ctx, " community "); err != nil {
		t.Fatalf("Topics() error = %v", err)
	}
	authorize(sessions, "session", "csrf", 7)
	topics.EXPECT().Create(ctx, int64(7), "community", "Go").Return(domain.CommunityTopic{Name: "Go"}, nil)
	if _, err := useCase.AddTopic(ctx, "session", "csrf", "community", " Go "); err != nil {
		t.Fatalf("AddTopic() error = %v", err)
	}
	authorize(sessions, "session", "csrf", 7)
	topics.EXPECT().Delete(ctx, int64(7), "community", "topic").Return(nil)
	if err := useCase.DeleteTopic(ctx, "session", "csrf", "community", " topic "); err != nil {
		t.Fatalf("DeleteTopic() error = %v", err)
	}
	if _, err := useCase.AddTopic(ctx, "", "", "community", "Go"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("AddTopic(unauthorized) error = %v", err)
	}
	authorize(sessions, "session", "csrf", 7)
	if _, err := useCase.AddTopic(ctx, "session", "csrf", "community", ""); !errors.Is(err, ErrInvalidCommunityTopic) {
		t.Fatalf("AddTopic(empty) error = %v", err)
	}
}

func TestCommunityUseCaseSubscriptionsAdminsAndAvatar(t *testing.T) {
	ctx := context.Background()
	useCase, communities, profiles, _, sessions := newUseCase(t)
	communityUID := "550e8400-e29b-41d4-a716-446655440000"
	profileUID := "660e8400-e29b-41d4-a716-446655440000"

	communities.EXPECT().List(ctx, "", 10).Return(domain.CommunityPage{Communities: []domain.Community{{UID: communityUID}}}, nil)
	if page, err := useCase.List(ctx, "", 10); err != nil || len(page.Communities) != 1 {
		t.Fatalf("List() = %+v, %v", page, err)
	}
	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(2)
	communities.EXPECT().ListSubscriptions(ctx, int64(7), "", 10).Return(domain.CommunityPage{}, nil)
	communities.EXPECT().MembershipRole(ctx, communityUID, int64(7)).Return("owner", nil)
	communities.EXPECT().ListAdmins(ctx, communityUID, "", 10).Return(domain.CommunityAdminsPage{Admins: []domain.CommunityMember{{Nickname: "admin"}}}, nil)
	if _, err := useCase.Subscriptions(ctx, "session", "", 10); err != nil {
		t.Fatalf("Subscriptions() error = %v", err)
	}
	if page, err := useCase.ListAdmins(ctx, "session", communityUID, "", 10); err != nil || len(page.Admins) != 1 {
		t.Fatalf("ListAdmins() = %+v, %v", page, err)
	}

	profiles.EXPECT().GetProfileIDByUID(ctx, profileUID).Return(int64(8), nil)
	communities.EXPECT().ListVisibleSubscriptions(ctx, profileUID, int64(8), int64(0), "", "", 10).Return(domain.CommunityPage{}, nil)
	if _, err := useCase.ProfileSubscriptions(ctx, profileUID, "", 10); err != nil {
		t.Fatalf("ProfileSubscriptions() error = %v", err)
	}

	authorize(sessions, "session", "csrf", 7)
	communities.EXPECT().Subscribe(ctx, int64(7), communityUID).Return(nil)
	if err := useCase.Subscribe(ctx, "session", "csrf", communityUID); err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	authorize(sessions, "session", "csrf", 7)
	communities.EXPECT().Unsubscribe(ctx, int64(7), communityUID).Return(nil)
	if err := useCase.Unsubscribe(ctx, "session", "csrf", communityUID); err != nil {
		t.Fatalf("Unsubscribe() error = %v", err)
	}
	authorize(sessions, "session", "csrf", 7)
	communities.EXPECT().AssignAdmin(ctx, int64(7), profileUID, communityUID, true).Return(nil)
	if err := useCase.AssignAdmin(ctx, "session", "csrf", communityUID, profileUID, true); err != nil {
		t.Fatalf("AssignAdmin() error = %v", err)
	}
	authorize(sessions, "session", "csrf", 7)
	communities.EXPECT().CreateAvatar(ctx, int64(7), communityUID, gomock.Any()).Return(domain.Avatar{ID: 1}, nil)
	if _, err := useCase.UploadAvatar(ctx, "session", "csrf", communityUID, domain.UploadAvatarRequest{Data: []byte("image")}); err != nil {
		t.Fatalf("UploadAvatar() error = %v", err)
	}
}

type failingIndex struct{ uid string }

func (i *failingIndex) IndexCommunity(ctx context.Context, c domain.Community) error {
	i.uid = c.UID
	return errors.New("search offline")
}
func (i *failingIndex) DeleteDocument(context.Context, string, string) error {
	return errors.New("search offline")
}
