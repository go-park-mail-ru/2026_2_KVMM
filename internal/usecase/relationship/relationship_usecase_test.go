package relationship

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"kvmm/internal/domain"
	relationshipmock "kvmm/internal/mocks/relationship"
	sessionmock "kvmm/internal/mocks/session"
	"kvmm/internal/repository"
	sessionusecase "kvmm/internal/usecase/session"
)

func TestRelationshipUseCaseMethods(t *testing.T) {
	ctrl := gomock.NewController(t)
	relationships := relationshipmock.NewMockrelationshipRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(relationships, sessionusecase.New(session))
	ctx := context.Background()
	relationship := domain.ProfileRelationship{ProfileIDMaster: 7, ProfileIDSlave: 2}

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(7)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(3)
	relationships.EXPECT().Create(gomock.Any(), int64(7), gomock.Any()).Return(relationship, nil)
	relationships.EXPECT().List(gomock.Any(), int64(7), gomock.Any()).Return(domain.RelationshipsResponse{}, nil)
	relationships.EXPECT().Types(ctx, int64(7)).Return(domain.RelationshipTypes{}, nil)
	relationships.EXPECT().Requests(gomock.Any(), int64(7), "friendship", "", 10).Return(domain.RelationshipsResponse{}, nil)
	relationships.EXPECT().Suggestions(gomock.Any(), int64(7), "", 10).Return(domain.RelationshipSuggestionsResponse{}, nil)
	relationships.EXPECT().Accept(gomock.Any(), int64(7), gomock.Any()).Return(relationship, nil)
	relationships.EXPECT().Cancel(gomock.Any(), int64(7), gomock.Any()).Return(relationship, nil)

	if _, err := useCase.Create(ctx, "session", "csrf", domain.CreateRelationshipRequest{RelationshipsType: domain.RelationshipTypeFriendship}); err != nil {
		t.Fatal(err)
	}
	if _, err := useCase.List(ctx, "session", domain.ListRelationshipsRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := useCase.Types(ctx, "session"); err != nil {
		t.Fatal(err)
	}
	if _, err := useCase.Requests(ctx, "session", "friendship", "", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := useCase.Suggestions(ctx, "session", "", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := useCase.Accept(ctx, "session", "csrf", domain.AcceptRelationshipRequest{RelationshipsType: domain.RelationshipTypeFriendship}); err != nil {
		t.Fatal(err)
	}
	if _, err := useCase.Cancel(ctx, "session", "csrf", domain.CancleRelationshipRequest{RelationshipsType: domain.RelationshipTypeFriendship}); err != nil {
		t.Fatal(err)
	}
}

func TestRelationshipUseCaseRejectsUnsupportedType(t *testing.T) {
	ctrl := gomock.NewController(t)
	relationships := relationshipmock.NewMockrelationshipRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(relationships, sessionusecase.New(session))

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil)
	if _, err := useCase.Create(context.Background(), "session", "csrf", domain.CreateRelationshipRequest{
		RelationshipsType: "blocked",
	}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Create(unsupported type) error = %v", err)
	}
}

func TestRelationshipUseCaseError(t *testing.T) {
	ctrl := gomock.NewController(t)
	relationships := relationshipmock.NewMockrelationshipRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(relationships, sessionusecase.New(session))
	session.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	relationships.EXPECT().Types(gomock.Any(), int64(7)).Return(domain.RelationshipTypes{}, repository.ErrRelationshipNotFound)
	if _, err := useCase.Types(context.Background(), "session"); !errors.Is(err, repository.ErrRelationshipNotFound) {
		t.Fatalf("Types() error = %v", err)
	}
}

func TestRelationshipUseCaseUUIDOperations(t *testing.T) {
	ctrl := gomock.NewController(t)
	relationships := relationshipmock.NewMockrelationshipRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(relationships, sessionusecase.New(session))
	ctx := context.Background()
	uid := "550e8400-e29b-41d4-a716-446655440000"
	relationship := domain.ProfileRelationship{ProfileIDMaster: 7, ProfileIDSlave: 2}
	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(3)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(3)
	relationships.EXPECT().CreateByUUID(gomock.Any(), int64(7), uid, domain.RelationshipTypeFriendship).Return(relationship, nil)
	relationships.EXPECT().AcceptByUUID(gomock.Any(), int64(7), uid, domain.RelationshipTypeFriendship).Return(relationship, nil)
	relationships.EXPECT().CancelByUUID(gomock.Any(), int64(7), uid, domain.RelationshipTypeFriendship).Return(relationship, nil)
	if _, err := useCase.CreateByUID(ctx, "session", "csrf", domain.CreateRelationshipRequest{ProfileUIDSlave: uid, RelationshipsType: domain.RelationshipTypeFriendship}); err != nil {
		t.Fatalf("CreateByUID() error = %v", err)
	}
	if _, err := useCase.AcceptByUID(ctx, "session", "csrf", domain.AcceptRelationshipRequest{ProfileUID: uid, RelationshipsType: domain.RelationshipTypeFriendship}); err != nil {
		t.Fatalf("AcceptByUID() error = %v", err)
	}
	if _, err := useCase.CancelByUID(ctx, "session", "csrf", domain.CancleRelationshipRequest{ProfileUID: uid, RelationshipsType: domain.RelationshipTypeFriendship}); err != nil {
		t.Fatalf("CancelByUID() error = %v", err)
	}
	if err := validateRelationshipType("blocked"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("validateRelationshipType() = %v", err)
	}
}
