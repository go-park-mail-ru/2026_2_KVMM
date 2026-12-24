package chat

import (
	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
	"net/http"
)

// Detail возвращает данные чата его участнику, включая пустые чаты.
func (h *ChatHandler) Detail(w http.ResponseWriter, r *http.Request) {
	uid, err := helpers.UUIDQuery(r, "chat_uid")
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_chat_uid", err.Error())
		return
	}
	ctx := domain.WithPrivacyViewer(r.Context(), domain.PrivacyViewer{Preview: r.URL.Query().Get("preview")})
	chat, err := h.useCase.ReadByUID(ctx, helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), uid)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, chat)
}
