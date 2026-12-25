package onlineconf

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
)

type presentationStore interface {
	PresentationPage(context.Context, string, string, int, int64) (domain.PresentationPage, error)
	Moderate(context.Context, domain.PresentationAction) error
	PresentationUpdate(context.Context) (domain.PresentationUpdate, error)
}
type presentationAccess interface {
	AuthorizePresentation(context.Context, string, string) error
	CheckScreen(context.Context, string) error
}
type presentationHandler struct {
	access presentationAccess
	store  presentationStore
	mu     sync.Mutex
	last   domain.PresentationUpdate
	until  time.Time
}

func (h *Handler) SetPresentation(access presentationAccess, store presentationStore) {
	h.presentation = &presentationHandler{access: access, store: store}
}

func (h *Handler) Presentation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	ctx, token := r.Context(), helpers.SessionCookie(r)
	p := h.presentation
	if r.Method == "POST" {
		if err := p.access.AuthorizePresentation(ctx, token, r.Header.Get("X-CSRF-Token")); err != nil {
			h.writeError(w, err)
			return
		}
		var a domain.PresentationAction
		if err := helpers.DecodeJSON(w, r, &a); err != nil {
			helpers.WriteError(w, 400, "invalid_action", "Некорректное действие")
			return
		}
		err := p.store.Moderate(ctx, a)
		if errors.Is(err, domain.ErrPresentationConflict) {
			helpers.WriteError(w, 409, "changed", "Заявка или сеанс уже изменились")
			return
		}
		if err != nil {
			h.writeError(w, err)
			return
		}
		w.WriteHeader(204)
		return
	}
	if err := h.useCase.CheckAccess(ctx, token); err != nil {
		h.writeError(w, err)
		return
	}
	q := r.URL.Query()
	status := q.Get("status")
	if status != "approved" && status != "blocked" && status != "users" {
		status = "pending"
	}
	page, err := p.store.PresentationPage(ctx, status, q.Get("cursor"), 30, 0)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, 200, page)
}

// One shared refresh for all open sockets. With no viewers there is no polling.
func (p *presentationHandler) refresh(ctx context.Context) (domain.PresentationUpdate, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Now().After(p.until) {
		u, err := p.store.PresentationUpdate(ctx)
		if err != nil {
			return u, err
		}
		p.last = u
		p.until = time.Now().Add(800 * time.Millisecond)
	}
	return p.last, nil
}

func (h *Handler) Stream(w http.ResponseWriter, r *http.Request) {
	token := helpers.SessionCookie(r)
	screen := r.URL.Query().Get("screen") == "1"
	check := h.useCase.CheckAccess
	if screen {
		check = h.presentation.access.CheckScreen
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	if err := check(ctx, token); err != nil {
		h.writeError(w, err)
		return
	}
	upgrader := websocket.Upgrader{}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(512)
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var previous string
	var heartbeat time.Time
	for {
		u, err := h.presentation.refresh(ctx)
		if err != nil {
			return
		}
		key := u.Session + u.Revision
		if key != previous || time.Now().After(heartbeat) {
			if time.Now().After(heartbeat) {
				if err = check(ctx, token); err != nil {
					return
				}
				heartbeat = time.Now().Add(10 * time.Second)
			}
			previous = key
			conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
			if screen {
				u.Revision = ""
			} else {
				u.Approved = nil
			}
			if err = conn.WriteJSON(u); err != nil {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
