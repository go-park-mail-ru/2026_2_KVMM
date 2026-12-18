// Package social extends the user service with account preferences and weekly introductions.
package social

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
	"io"
	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/postsconfig"
	"kvmm/internal/repository"
	"kvmm/internal/usecase/session"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
	_ "time/tzdata"
)

type Service struct {
	db             *repository.Pool
	sessions       *session.UseCase
	conf           atomic.Pointer[options]
	messageEdited  func(int64, string, string, string, time.Time)
	messageDeleted func(int64, string, string, time.Time)
}

func decodeWeeklyAction(w http.ResponseWriter, r *http.Request, in *input) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(in); err != nil {
		return err
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return invalid
	}
	return nil
}

type options struct {
	flags  domain.OnlineConfSnapshot
	values map[string]int
}

var defaults = map[string]int{
	"duration_days":             7,
	"offer_ttl_hours":           24,
	"max_offers_per_week":       3,
	"rematch_cooldown_hours":    12,
	"repeat_pair_cooldown_days": 90,
	"final_question_count":      10,
	"final_completion_hours":    72,
	"correct_answer_xp":         5,
	"daily_challenge_xp":        10,
	"final_completion_xp":       30,
}

func (o *options) flag(id int64, name string) bool {
	f, ok := o.flags.Flags[name]
	return ok && postsconfig.FlagEnabled(f, id, domain.OnlineConfScopeFrontend, name)
}
func (o *options) pair(a, b int64, name string) bool { return o.flag(a, name) && o.flag(b, name) }
func (s *Service) refresh(ctx context.Context) error {
	repo := repository.NewOnlineConfRepository(s.db)
	flags, err := repo.Snapshot(ctx, domain.OnlineConfScopeFrontend)
	if err != nil {
		return err
	}
	o := &options{flags: flags, values: map[string]int{}}
	for key, value := range defaults {
		o.values[key] = value
	}
	s.conf.Store(o)
	return nil
}

// SetMessageDeletedNotifier подключает уведомление об удалении сообщения.
func (s *Service) SetMessageDeletedNotifier(notify func(int64, string, string, time.Time)) {
	s.messageDeleted = notify
}

// SetMessageEditedNotifier подключает уведомление об изменении сообщения.
func (s *Service) SetMessageEditedNotifier(notify func(int64, string, string, string, time.Time)) {
	s.messageEdited = notify
}

func New(db *repository.Pool, sessions *session.UseCase) *Service {
	return &Service{db: db, sessions: sessions}
}
func (s *Service) Run(ctx context.Context, log *zap.Logger) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		if err := s.refresh(ctx); err != nil {
			log.Warn("social configuration unavailable")
		} else if err := s.tick(ctx); err != nil {
			log.Warn("weekly scheduler failed", zap.Error(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type problem struct {
	status  int
	message string
}

func (p problem) Error() string { return p.message }

var forbidden = problem{403, "Действие недоступно"}
var stale = problem{409, "Состояние изменилось. Обновите страницу."}
var invalid = problem{400, "Проверьте введённые данные"}

type input struct {
	Text   string `json:"text"`
	Target string `json:"target"`

	Action string `json:"action"`
	ID     string `json:"id"`

	Round   int   `json:"round"`
	Guess   bool  `json:"guess"`
	Answers []int `json:"answers"`
}

func (s *Service) Handler(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	filtered := Protect(next, s.db, s.sessions)
	mux.Handle("/", filtered)
	mux.HandleFunc("GET /api/profiles/{uid}/interests", s.interests(filtered))
	mux.HandleFunc("GET /api/profile/settings", s.serve)
	mux.HandleFunc("PATCH /api/profile/settings/{section}", s.serve)
	mux.HandleFunc("POST /api/profile/note", s.serve)
	mux.HandleFunc("POST /api/profile/safety", s.serve)
	mux.HandleFunc("GET /api/profile/weekly", s.serve)
	mux.HandleFunc("POST /api/profile/weekly", s.serve)
	mux.HandleFunc("/api/profile/interests", s.interests(next))
	mux.HandleFunc("/api/profile/interests/", s.interests(next))
	return mux
}
func (s *Service) interests(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, _, err := s.sessions.Read(helpers.SessionCookie(r))
		opts := s.conf.Load()
		if err != nil {
			id = 0
		}
		if opts == nil || !opts.flag(id, "settings") {
			if r.Method == "GET" {
				helpers.WriteJSON(w, 200, domain.ProfileInterestsResponse{ProfileUID: r.PathValue("uid"), Interests: []domain.Interest{}})
				return
			}
			helpers.WriteError(w, 403, "feature_disabled", "Интересы отключены")
			return
		}
		next.ServeHTTP(w, r)
	}
}
func (s *Service) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	cookie := helpers.SessionCookie(r)
	id, _, err := s.sessions.Read(cookie)
	if err != nil {
		helpers.WriteError(w, 401, "unauthorized", "Войдите в аккаунт")
		return
	}
	if r.Method != "GET" {
		if _, err = s.sessions.Authorize(cookie, r.Header.Get("X-CSRF-Token")); err != nil {
			helpers.WriteError(w, 403, "csrf_failed", "Обновите страницу")
			return
		}
	}
	opts := s.conf.Load()
	if opts == nil {
		helpers.WriteError(w, 503, "unavailable", "Сервис запускается")
		return
	}
	ctx := r.Context()
	var result any
	if strings.HasSuffix(r.URL.Path, "/safety") || strings.HasSuffix(r.URL.Path, "/note") {
		var in input
		if helpers.DecodeJSON(w, r, &in) != nil {
			err = invalid
		} else if strings.HasSuffix(r.URL.Path, "/note") {
			err = s.note(ctx, id, in)
		} else {
			err = s.safety(ctx, id, opts, in)
		}
		result = object{"ok": err == nil}
	} else if strings.HasSuffix(r.URL.Path, "/weekly") {
		if r.Method == "POST" {
			var in input
			if decodeWeeklyAction(w, r, &in) != nil {
				err = invalid
			} else {
				err = s.act(ctx, id, opts, in)
			}
		}
		if err == nil {
			result, err = s.weekly(ctx, id, opts, r.URL.Query().Get("id"))
		}
	} else if !opts.flag(id, "settings") {
		err = forbidden
	} else {
		if r.Method == "PATCH" {
			var changes object
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&changes) != nil {
				err = invalid
			} else {
				err = s.save(ctx, id, opts, r.PathValue("section"), changes)
			}
		}
		if err == nil {
			result, err = s.settings(ctx, id, opts)
		}
	}
	if err != nil {
		var p problem
		if errors.As(err, &p) {
			helpers.WriteError(w, p.status, "social_error", p.message)
		} else if errors.Is(err, pgx.ErrNoRows) {
			helpers.WriteError(w, 404, "not_found", "Запись недоступна")
		} else {
			helpers.WriteInternalError(w, "social", err)
		}
		return
	}
	helpers.WriteJSON(w, 200, result)
}

type section struct {
	table  string
	fields map[string]string
}

var sections = map[string]section{
	"general":       {"profile_settings", map[string]string{"theme": "system light dark", "timezone": "tz", "seasonal_effects": "bool", "animations_enabled": "bool"}},
	"privacy":       {"profile_privacy", map[string]string{"profile_name": "all friends self", "surname": "all friends self", "patronymic": "all friends self", "gender": "all friends self", "age": "all friends self", "birthday": "all friends self", "bio": "all friends self", "city": "all friends self", "education": "all friends self", "workplace": "all friends self", "interests": "all friends self", "friends": "all friends self", "communities": "all friends self", "messages": "all friends nobody", "requests": "all friends nobody"}},
	"notifications": {"notification_settings", map[string]string{"messages": "bool", "friend_requests": "bool", "likes": "bool", "comments": "bool", "reposts": "bool", "community": "bool", "matching": "bool", "reminders": "bool", "final": "bool"}},
	"matching":      {"matching_settings", map[string]string{"enabled": "bool", "frequency": "weekly fortnight monthly manual", "mode": "similar mixed surprise", "goal": "friend interests talk", "pace": "daily slow often", "auto_rematch": "bool", "games_enabled": "bool", "paused": "bool", "skip_next": "bool", "use_interests": "bool"}},
}

func ensure(ctx context.Context, tx pgx.Tx, id int64) error {
	for _, key := range []string{"general", "privacy", "notifications", "matching"} {
		if _, err := tx.Exec(ctx, "INSERT INTO "+sections[key].table+"(profile_id) VALUES($1) ON CONFLICT DO NOTHING", id); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) settings(ctx context.Context, id int64, o *options) (object, error) {
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = ensure(ctx, tx, id); e != nil {
		return nil, e
	}
	var out object
	e = tx.QueryRow(ctx, `SELECT jsonb_build_object('general',to_jsonb(g)-'profile_id','privacy',to_jsonb(p)-'profile_id',
 'notifications',to_jsonb(n)-'profile_id','matching',to_jsonb(m)-'profile_id',
 'catalog',ARRAY(SELECT name FROM interest WHERE listed ORDER BY name),
 'blocks',COALESCE((SELECT jsonb_agg(jsonb_build_object('uid',u.uid,'nickname',u.nickname,'avatar_url',(SELECT media_path FROM profile_avatar a JOIN media f ON f.id=a.media_id WHERE a.profile_id=u.id AND a.deleted_at IS NULL AND f.deleted_at IS NULL ORDER BY a.created_at DESC LIMIT 1))) FROM profile_block b JOIN profile u ON b.target_id=u.id WHERE b.owner_id=$1),'[]'))
 FROM profile_settings g JOIN profile_privacy p USING(profile_id) JOIN notification_settings n USING(profile_id)
 JOIN matching_settings m USING(profile_id) WHERE profile_id=$1`, id).Scan(&out)
	if e != nil {
		return nil, e
	}
	if !o.flag(id, "settings") {
		delete(out, "catalog")
	}
	return out, tx.Commit(ctx)
}
func (s *Service) save(ctx context.Context, id int64, o *options, key string, changes object) error {
	spec, ok := sections[key]
	if !ok || len(changes) == 0 {
		return invalid
	}
	if !o.flag(id, "settings") {
		return forbidden
	}
	sets := []string{"updated_at=now()"}
	args := []any{id}
	for field, val := range changes {
		kind, ok := spec.fields[field]
		if !ok {
			return invalid
		}
		switch kind {
		case "bool":
			if _, ok := val.(bool); !ok {
				return invalid
			}
		case "tz":
			str, ok := val.(string)
			if !ok || len(str) > 64 || str == "" || str == "Local" {
				return invalid
			}
			if _, err := time.LoadLocation(str); err != nil {
				return invalid
			}
		default:
			str, ok := val.(string)
			if !ok || str == "" || strings.Contains(str, " ") || !strings.Contains(" "+kind+" ", " "+str+" ") {
				return invalid
			}
		}
		if field == "seasonal_effects" && !o.flag(id, "snow_enabled") {
			return forbidden
		}
		args = append(args, val)
		sets = append(sets, fmt.Sprintf("%s=$%d", field, len(args)))
	}
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = ensure(ctx, tx, id); e != nil {
		return e
	}
	if key == "matching" {
		if changes["enabled"] == true && !adult(ctx, tx, id) {
			return problem{400, "Для участия укажите дату рождения в профиле. Участие доступно с 18 лет."}
		}
		if changes["enabled"] == false || changes["paused"] == true || changes["skip_next"] == true {
			if e = cancelOffer(ctx, tx, id, o); e != nil {
				return e
			}
			sets = append(sets, "requested_at=NULL")
		}
	}
	if _, e = tx.Exec(ctx, "UPDATE "+spec.table+" SET "+strings.Join(sets, ",")+" WHERE profile_id=$1", args...); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
