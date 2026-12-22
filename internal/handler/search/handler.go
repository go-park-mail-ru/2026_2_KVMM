package search

import (
	"encoding/base64"

	"errors"

	"net/http"
	"strconv"
	"strings"

	"kvmm/internal/handler/helpers"
	searchusecase "kvmm/internal/usecase/search"
)

type Handler struct{ usecase *searchusecase.UseCase }

const BackfillPageSize = 500

func NewHandler(u *searchusecase.UseCase) *Handler { return &Handler{usecase: u} }
func params(r *http.Request) (string, int, int, error) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if n := len([]rune(q)); n < 2 || n > 128 {
		return "", 0, 0, errors.New("q must contain 2 to 128 characters")
	}
	from := 0
	if c := r.URL.Query().Get("cursor"); c != "" {
		b, e := base64.RawURLEncoding.DecodeString(c)
		if e != nil {
			return "", 0, 0, errors.New("invalid cursor")
		}
		from, e = strconv.Atoi(string(b))
		if e != nil || from < 0 || from > 10000 {
			return "", 0, 0, errors.New("invalid cursor")
		}
	}
	limit := 20
	if v := r.URL.Query().Get("limit"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil || n < 1 || n > 50 {
			return "", 0, 0, errors.New("limit must be from 1 to 50")
		}
		limit = n
	}
	return q, from, limit, nil
}

// SearchProfiles godoc
// @Summary Поиск пользователей
// @Description Ищет по nickname, profile_name и surname. Страница сортируется по релевантности
// @Tags search
// @Produce json
// @Param q query string true "Поисковая строка, от 2 до 128 символов" minlength(2) maxlength(128)
// @Param cursor query string false "Непрозрачный курсор из next_cursor предыдущего ответа"
// @Param limit query int false "Размер страницы от 1 до 50" default(20) minimum(1) maximum(50)
// @Success 200 {object} domain.SearchProfilesResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/profiles/search [get]
func (h *Handler) Profiles(w http.ResponseWriter, r *http.Request) {
	q, from, limit, err := params(r)
	if err != nil {
		helpers.WriteError(w, 400, "validation_error", err.Error())
		return
	}
	out, err := h.usecase.Profiles(r.Context(), q, from, limit, helpers.SessionCookie(r), r.URL.Query().Get("preview"))
	if err != nil {
		helpers.WriteInternalError(w, "search.profiles", err)
		return
	}
	helpers.WriteJSON(w, 200, out)
}

// SearchCommunities godoc
// @Summary Поиск сообществ
// @Description Ищет по названию сообщества. Страница сортируется по релевантности
// @Tags search
// @Produce json
// @Param q query string true "Поисковая строка, от 2 до 128 символов" minlength(2) maxlength(128)
// @Param cursor query string false "Непрозрачный курсор из next_cursor предыдущего ответа"
// @Param limit query int false "Размер страницы от 1 до 50" default(20) minimum(1) maximum(50)
// @Success 200 {object} domain.SearchCommunitiesResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/communities/search [get]
func (h *Handler) Communities(w http.ResponseWriter, r *http.Request) {
	q, from, limit, err := params(r)
	if err != nil {
		helpers.WriteError(w, 400, "validation_error", err.Error())
		return
	}
	out, err := h.usecase.Communities(r.Context(), q, from, limit)
	if err != nil {
		helpers.WriteInternalError(w, "search.communities", err)
		return
	}
	helpers.WriteJSON(w, 200, out)
}
