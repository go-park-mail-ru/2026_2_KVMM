package community

import (
	"errors"
	"net/http"

	"kvmm/internal/handler/helpers"
	communityusecase "kvmm/internal/usecase/community"
)

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, communityusecase.ErrUnauthorized):
		helpers.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
	case errors.Is(err, communityusecase.ErrInvalidCSRF):
		helpers.WriteError(w, http.StatusForbidden, "csrf_failed", "valid X-CSRF-Token header is required")
	case errors.Is(err, communityusecase.ErrCommunityForbidden):
		helpers.WriteError(w, http.StatusForbidden, "forbidden", "insufficient community permissions")
	case errors.Is(err, communityusecase.ErrCommunityNotFound), errors.Is(err, communityusecase.ErrCommunityMemberNotFound):
		helpers.WriteError(w, http.StatusNotFound, "not_found", "community or membership not found")
	case errors.Is(err, communityusecase.ErrCommunityConflict):
		helpers.WriteError(w, http.StatusConflict, "conflict", "community name is already in use")
	case errors.Is(err, communityusecase.ErrCommunityTopicNotFound):
		helpers.WriteError(w, http.StatusNotFound, "topic_not_found", "community topic not found")
	case errors.Is(err, communityusecase.ErrProfileNotFound):
		helpers.WriteError(w, http.StatusNotFound, "profile_not_found", "profile not found")
	case errors.Is(err, communityusecase.ErrInvalidCommunity):
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, communityusecase.ErrInvalidCommunityTopic):
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, communityusecase.ErrCommunityTopicLimit):
		helpers.WriteError(w, http.StatusConflict, "topic_limit", "maximum 20 active community topics are allowed")
	case errors.Is(err, communityusecase.ErrCommunityTopicConflict):
		helpers.WriteError(w, http.StatusConflict, "topic_exists", "community topic already exists")
	case errors.Is(err, communityusecase.ErrInvalidAvatar):
		helpers.WriteError(w, http.StatusBadRequest, "invalid_avatar", "avatar must be a valid image no larger than 10 MB")
	default:
		helpers.WriteInternalError(w, "community", err)
	}
}

// communityPagination читает UUID-курсор списка сообществ и сохраняет прежний размер первой страницы.
func communityPagination(r *http.Request) (string, int, error) {
	cursor, limit, err := helpers.UUIDPagination(r, 50)
	if err != nil {
		return "", 0, err
	}
	if r.URL.Query().Get("limit") == "" {
		limit = 10
	}
	return cursor, limit, nil
}
