package relationship

import (
	"context"

	"kvmm/internal/domain"
	"kvmm/internal/logging"
	sessionusecase "kvmm/internal/usecase/session"
)

var (
	ErrUnauthorized = sessionusecase.ErrUnauthorized
	ErrInvalidCSRF  = sessionusecase.ErrInvalidCSRF
	ErrConflict     = domain.ErrRelationshipConflict // у пары уже есть активная связь
	ErrNotFound     = domain.ErrRelationshipNotFound // связь или профиль не найдены
	ErrInvalid      = domain.ErrInvalidRelationship  // некорректные данные
)

type relationshipRepository interface {
	Create(context.Context, int64, domain.CreateRelationshipRequest) (domain.ProfileRelationship, error)
	CreateByUUID(context.Context, int64, string, string) (domain.ProfileRelationship, error)
	AcceptByUUID(context.Context, int64, string, string) (domain.ProfileRelationship, error)
	CancelByUUID(context.Context, int64, string, string) (domain.ProfileRelationship, error)
	List(context.Context, int64, domain.ListRelationshipsRequest) (domain.RelationshipsResponse, error)
	Requests(context.Context, int64, string, string, int) (domain.RelationshipsResponse, error)
	Types(context.Context, int64) (domain.RelationshipTypes, error)
	Suggestions(context.Context, int64, string, int) (domain.RelationshipSuggestionsResponse, error)
	Accept(context.Context, int64, domain.AcceptRelationshipRequest) (domain.ProfileRelationship, error)
	Cancel(context.Context, int64, domain.CancleRelationshipRequest) (domain.ProfileRelationship, error)
}

// UseCase содержит сценарии работы со связями пользователей
type UseCase struct {
	relationships relationshipRepository
	sessions      *sessionusecase.UseCase
}

// New создаёт usecase связей
func New(
	relationships relationshipRepository,
	sessions *sessionusecase.UseCase,
) *UseCase {
	return &UseCase{relationships: relationships, sessions: sessions}
}

// Create отправляет запрос на связь выбранного вида
func (u *UseCase) Create(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	req domain.CreateRelationshipRequest,
) (domain.ProfileRelationship, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.ProfileRelationship{}, err
	}
	if err := validateRelationshipType(req.RelationshipsType); err != nil {
		return domain.ProfileRelationship{}, err
	}
	relationship, err := u.relationships.Create(withViewer(ctx, userID), userID, req)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "relationship", "create relationship", err)
	}
	return relationship, err
}

// CreateByUID отправляет запрос на связь по UUID пользователя
func (u *UseCase) CreateByUID(ctx context.Context, sessionToken, csrfToken string, req domain.CreateRelationshipRequest) (domain.ProfileRelationship, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.ProfileRelationship{}, err
	}
	if err := validateRelationshipType(req.RelationshipsType); err != nil {
		return domain.ProfileRelationship{}, err
	}
	relationship, err := u.relationships.CreateByUUID(withViewer(ctx, userID), userID, req.ProfileUIDSlave, req.RelationshipsType)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "relationship", "create relationship", err)
	}
	return relationship, err
}

// List возвращает связи текущего пользователя
func (u *UseCase) List(
	ctx context.Context,
	sessionToken string,
	req domain.ListRelationshipsRequest,
) (domain.RelationshipsResponse, error) {
	userID, _, err := u.sessions.Read(sessionToken)
	if err != nil {
		return domain.RelationshipsResponse{}, err
	}
	if req.RelationshipsType != "" {
		if err := validateRelationshipType(req.RelationshipsType); err != nil {
			return domain.RelationshipsResponse{}, err
		}
	}
	response, err := u.relationships.List(withViewer(ctx, userID), userID, req)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "relationship", "list relationships", err)
	}
	return response, err
}

// Types возвращает виды активных связей текущего пользователя
func (u *UseCase) Types(ctx context.Context, sessionToken string) (domain.RelationshipTypes, error) {
	userID, _, err := u.sessions.Read(sessionToken)
	if err != nil {
		return domain.RelationshipTypes{}, err
	}
	types, err := u.relationships.Types(ctx, userID)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "relationship", "list relationship types", err)
	}
	return types, err
}

// Requests возвращает входящие запросы на связь
func (u *UseCase) Requests(
	ctx context.Context,
	sessionToken string,
	typeName string,
	cursor string,
	limit int,
) (domain.RelationshipsResponse, error) {
	userID, _, err := u.sessions.Read(sessionToken)
	if err != nil {
		return domain.RelationshipsResponse{}, err
	}
	if typeName != "" {
		if err := validateRelationshipType(typeName); err != nil {
			return domain.RelationshipsResponse{}, err
		}
	}
	response, err := u.relationships.Requests(withViewer(ctx, userID), userID, typeName, cursor, limit)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "relationship", "list relationship requests", err)
	}
	return response, err
}

// Suggestions возвращает друзей друзей, отсортированных по числу общих связей
func (u *UseCase) Suggestions(
	ctx context.Context,
	sessionToken string,
	cursor string,
	limit int,
) (domain.RelationshipSuggestionsResponse, error) {
	userID, _, err := u.sessions.Read(sessionToken)
	if err != nil {
		return domain.RelationshipSuggestionsResponse{}, err
	}
	response, err := u.relationships.Suggestions(withViewer(ctx, userID), userID, cursor, limit)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "relationship", "list relationship suggestions", err)
	}
	return response, err
}

// Accept подтверждает входящий запрос на связь
func (u *UseCase) Accept(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	req domain.AcceptRelationshipRequest,
) (domain.ProfileRelationship, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.ProfileRelationship{}, err
	}
	if err := validateRelationshipType(req.RelationshipsType); err != nil {
		return domain.ProfileRelationship{}, err
	}
	relationship, err := u.relationships.Accept(withViewer(ctx, userID), userID, req)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "relationship", "accept relationship", err)
	}
	return relationship, err
}

// AcceptByUID подтверждает запрос на связь по UUID пользователя
func (u *UseCase) AcceptByUID(ctx context.Context, sessionToken, csrfToken string, req domain.AcceptRelationshipRequest) (domain.ProfileRelationship, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.ProfileRelationship{}, err
	}
	if err := validateRelationshipType(req.RelationshipsType); err != nil {
		return domain.ProfileRelationship{}, err
	}
	return u.relationships.AcceptByUUID(withViewer(ctx, userID), userID, req.ProfileUID, req.RelationshipsType)
}

// Cancel отменяет запрос или закрывает активную связь
func (u *UseCase) Cancel(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	req domain.CancleRelationshipRequest,
) (domain.ProfileRelationship, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.ProfileRelationship{}, err
	}
	if err := validateRelationshipType(req.RelationshipsType); err != nil {
		return domain.ProfileRelationship{}, err
	}
	relationship, err := u.relationships.Cancel(withViewer(ctx, userID), userID, req)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "relationship", "cancel relationship", err)
	}
	return relationship, err
}

// CancelByUID закрывает связь по UUID пользователя
func (u *UseCase) CancelByUID(ctx context.Context, sessionToken, csrfToken string, req domain.CancleRelationshipRequest) (domain.ProfileRelationship, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.ProfileRelationship{}, err
	}
	if err := validateRelationshipType(req.RelationshipsType); err != nil {
		return domain.ProfileRelationship{}, err
	}
	return u.relationships.CancelByUUID(withViewer(ctx, userID), userID, req.ProfileUID, req.RelationshipsType)
}

// validateRelationshipType проверяет поддерживаемые виды связей
func validateRelationshipType(typeName string) error {
	switch typeName {
	case domain.RelationshipTypeFriendship, domain.RelationshipTypeFamily:
		return nil
	default:
		return ErrInvalid
	}
}

func withViewer(ctx context.Context, id int64) context.Context {
	viewer, _ := domain.PrivacyViewerFromContext(ctx)
	viewer.ID = id
	return domain.WithPrivacyViewer(ctx, viewer)
}
