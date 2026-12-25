package social

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
	"kvmm/internal/domain"
	"kvmm/internal/repository"
)

func mockWeeklyTx(t *testing.T) (context.Context, pgxmock.PgxPoolIface, domain.SocialTransaction) {
	t.Helper()
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	pool.ExpectBegin()
	ctx := context.Background()
	tx, err := repository.NewSocialRepository(pool).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		pool.Close()
	})
	return ctx, pool, tx
}
func TestWeeklyEligibilityAndRequests(t *testing.T) {
	ctx, pool, tx := mockWeeklyTx(t)
	opts := &options{flags: domain.OnlineConfSnapshot{Flags: map[string]domain.OnlineConfFlagSnapshot{"settings": {Rollout: 100}}}, values: map[string]int{"max_offers_per_week": 3}}
	pool.ExpectQuery("SELECT CASE").WithArgs(int64(1)).WillReturnRows(pgxmock.NewRows([]string{"message"}).AddRow(""))
	pool.ExpectExec("UPDATE matching_settings SET requested_at").WithArgs(int64(1), 3).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := request(ctx, tx, 1, opts); err != nil {
		t.Fatalf("allowed: %v", err)
	}
	pool.ExpectQuery("SELECT CASE").WithArgs(int64(1)).WillReturnRows(pgxmock.NewRows([]string{"message"}).AddRow(""))
	pool.ExpectExec("UPDATE matching_settings SET requested_at").WithArgs(int64(1), 3).WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	var p problem
	if err := request(ctx, tx, 1, opts); !errors.As(err, &p) || p.Kind != domain.SocialRateLimited {
		t.Fatalf("rate limit: %v", err)
	}
	pool.ExpectQuery("SELECT CASE").WithArgs(int64(2)).WillReturnRows(pgxmock.NewRows([]string{"message"}).AddRow("Участие доступно с 18 лет."))
	if err := request(ctx, tx, 2, opts); !errors.As(err, &p) || p.Kind != domain.SocialInvalid {
		t.Fatalf("minor: %v", err)
	}
	pool.ExpectQuery("SELECT CASE").WithArgs(int64(3)).WillReturnError(pgx.ErrNoRows)
	if err := checkAdult(ctx, tx, 3); !errors.Is(err, forbidden) {
		t.Fatalf("missing: %v", err)
	}
	if err := request(ctx, tx, 1, &options{}); !errors.Is(err, forbidden) {
		t.Fatalf("disabled: %v", err)
	}
}
func TestWeeklyGameStages(t *testing.T) {
	cases := []struct {
		name            string
		self, guess     int
		mine, predicted bool
		stage           string
	}{{"self", 0, 0, false, false, "self"}, {"waiting", 1, 0, true, false, "wait_self"}, {"guess", 2, 0, true, false, "guess"}, {"wait result", 2, 1, true, true, "wait_results"}, {"result", 2, 2, true, true, "results"}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, pool, tx := mockWeeklyTx(t)
			m := match{ID: "id", Me: 1}
			pool.ExpectQuery("SELECT prompt,format").WithArgs("id", 1, int64(1)).WillReturnRows(pgxmock.NewRows([]string{"prompt", "format", "choices", "answers"}).AddRow("Question", "single", []string{"a", "b"}, []int{1, 2, 2, 1}))
			pool.ExpectQuery("SELECT count\\(DISTINCT profile_id\\)").WithArgs("id", 1, int64(1)).WillReturnRows(pgxmock.NewRows([]string{"self", "guess", "mine", "predicted"}).AddRow(tc.self, tc.guess, tc.mine, tc.predicted))
			g, err := m.game(ctx, tx, 1)
			if err != nil || g.Stage != tc.stage || len(g.Questions) != 1 {
				t.Fatalf("game=%+v err=%v", g, err)
			}
			if tc.stage == "results" && (g.Hits != 2 || g.Total != 2 || len(g.Questions[0].Reveal) != 4) {
				t.Fatal("missing final results")
			}
			if tc.stage != "results" && (g.Hits != 0 || g.Total != 0 || len(g.Questions[0].Reveal) != 0) {
				t.Fatal("answers leaked before both participants finished")
			}
		})
	}
}
func TestWeeklyMatchState(t *testing.T) {
	now := time.Now()
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	enabled := &options{flags: domain.OnlineConfSnapshot{Flags: map[string]domain.OnlineConfFlagSnapshot{"settings": {Rollout: 100}}}}
	m := match{Me: 1, Peer: 2, Status: "active", Day: 1, Days: 7, End: &future, Final: &future}
	if !m.available(enabled, 1) || m.available(enabled, 2) || m.available(enabled, 7) || m.available(enabled, 0) {
		t.Fatal("daily availability")
	}
	m.Status = "final"
	if !m.available(enabled, 0) {
		t.Fatal("final game unavailable")
	}
	m.Final = &past
	if m.available(enabled, 0) {
		t.Fatal("expired final game available")
	}
	ctx, pool, tx := mockWeeklyTx(t)
	if _, err := readMatch(ctx, tx, "bad", 1, true); !errors.Is(err, invalid) {
		t.Fatalf("invalid uid: %v", err)
	}
	pool.ExpectExec("UPDATE weekly_match SET status").WithArgs("id", "declined").WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectExec("UPDATE weekly_match_member SET reserved=false").WithArgs("id").WillReturnResult(pgxmock.NewResult("UPDATE", 2))
	pool.ExpectExec("UPDATE matching_settings SET next_at").WithArgs(int64(1), int64(2), 12).WillReturnResult(pgxmock.NewResult("UPDATE", 2))
	if err := (match{ID: "id", Status: "pending", Me: 1, Peer: 2}).close(ctx, tx, "declined", &options{values: map[string]int{"rematch_cooldown_hours": 12}}); err != nil {
		t.Fatal(err)
	}
}

func expectDailyView(pool pgxmock.PgxPoolIface, id string, me int64, format string, choices []string, mine, peer *string) {
	pool.ExpectExec("SELECT id FROM weekly_match WHERE id=").WithArgs(id).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	pool.ExpectQuery("SELECT prompt,format").WithArgs(id, 1, me).WillReturnRows(pgxmock.NewRows([]string{"prompt", "format", "choices", "answers"}).AddRow("Question", format, choices, []int{}))
	pool.ExpectQuery("SELECT max\\(coalesce").WithArgs(id, 1, me, "task:1").WillReturnRows(pgxmock.NewRows([]string{"mine", "peer", "xp"}).AddRow(mine, peer, 10))
}
func TestDailyQuestionViewsAndAnswers(t *testing.T) {
	ctx, pool, tx := mockWeeklyTx(t)
	m := match{ID: "id", Me: 1, Day: 1}
	yes := "Yes"
	no := "No"
	empty := ""
	for _, tc := range []struct {
		name       string
		mine, peer *string
		stage      string
	}{{"unanswered", nil, nil, "self"}, {"waiting", &yes, nil, "waiting"}, {"both", &yes, &no, "results"}, {"skipped", &empty, &no, "skipped"}} {
		t.Run(tc.name, func(t *testing.T) {
			expectDailyView(pool, "id", 1, "text", nil, tc.mine, tc.peer)
			out, err := m.dayView(ctx, tx)
			if err != nil || out.Stage != tc.stage {
				t.Fatalf("view=%v err=%v", out, err)
			}
			if tc.stage == "results" && (out.Mine != "Yes" || out.Peer != "No" || out.XP != 10) {
				t.Fatalf("answers=%v", out)
			}
		})
	}
	opts := &options{values: map[string]int{"daily_challenge_xp": 10}}
	for _, tc := range []struct {
		name, format, text string
		choices            []string
		answers            []int
		action             string
		wantErr            error
	}{
		{"empty text", "text", "  ", nil, nil, "answer", invalid},
		{"single missing", "single", "", []string{"A", "B"}, nil, "answer", invalid},
		{"invalid choice", "multi", "", []string{"A", "B"}, []int{3}, "answer", invalid},
		{"duplicate choice", "multi", "", []string{"A", "B"}, []int{1, 1}, "answer", invalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectDailyView(pool, "id", 1, tc.format, tc.choices, nil, nil)
			err := m.answerDay(ctx, tx, opts, input{Action: tc.action, Text: tc.text, Answers: tc.answers})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("answer: %v", err)
			}
		})
	}
	expectDailyView(pool, "id", 1, "text", nil, nil, nil)
	pool.ExpectExec("INSERT INTO weekly_answer").WithArgs("id", int64(1), 1, "Hello").WillReturnResult(pgxmock.NewResult("INSERT", 1))
	pool.ExpectQuery("SELECT max\\(coalesce").WithArgs("id", 1, int64(1), "task:1").WillReturnRows(pgxmock.NewRows([]string{"mine", "peer", "xp"}).AddRow(&yes, nil, 0))
	if err := m.answerDay(ctx, tx, opts, input{Action: "answer", Text: "  Hello  "}); err != nil {
		t.Fatalf("answer: %v", err)
	}
	if err := m.answerDay(ctx, tx, opts, input{Action: "answer", Guess: true}); !errors.Is(err, invalid) {
		t.Fatalf("guess: %v", err)
	}
}
func TestWeeklyPairingAndRanking(t *testing.T) {
	ctx, pool, tx := mockWeeklyTx(t)
	opts := &options{values: map[string]int{"repeat_pair_cooldown_days": 90, "offer_ttl_hours": 24}}
	candidates := []candidate{{ID: 1, Interests: []string{"go"}}, {ID: 2, Interests: []string{"go"}}, {ID: 3, Interests: []string{"books"}}}
	pool.ExpectQuery("SELECT b FROM unnest").WithArgs(int64(1), []int64{2, 3}, 90).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(2)).AddRow(int64(3)))
	pool.ExpectExec("WITH offer AS").WithArgs(24, []int64{1, 2}).WillReturnResult(pgxmock.NewResult("INSERT", 2))
	pool.ExpectExec("UPDATE matching_settings SET requested_at").WithArgs(int64(1), int64(2)).WillReturnResult(pgxmock.NewResult("UPDATE", 2))
	if err := pair(ctx, tx, candidates, opts); err != nil {
		t.Fatal(err)
	}
}

func expectSafe(pool pgxmock.PgxPoolIface, me, peer int64, safe bool) {
	for _, id := range []int64{me, peer} {
		pool.ExpectQuery("SELECT CASE").WithArgs(id).WillReturnRows(pgxmock.NewRows([]string{"message"}).AddRow(""))
	}
	pool.ExpectQuery("SELECT NOT is_blocked").WithArgs(me, peer).WillReturnRows(pgxmock.NewRows([]string{"safe"}).AddRow(safe))
}
func TestWeeklyActionsAndFinalization(t *testing.T) {
	ctx, pool, tx := mockWeeklyTx(t)
	future := time.Now().Add(time.Hour)
	opts := &options{flags: domain.OnlineConfSnapshot{Flags: map[string]domain.OnlineConfFlagSnapshot{"settings": {Rollout: 100}}}, values: map[string]int{"rematch_cooldown_hours": 12}}
	m := match{ID: "id", Status: "pending", Me: 1, Peer: 2, Expires: future, Final: &future}
	expectSafe(pool, 1, 2, true)
	pool.ExpectExec("UPDATE weekly_match_member SET accepted=true").WithArgs("id", int64(1)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectQuery("SELECT bool_and").WithArgs("id").WillReturnRows(pgxmock.NewRows([]string{"both"}).AddRow(false))
	if err := m.accept(ctx, tx, opts); err != nil {
		t.Fatalf("accept: %v", err)
	}
	m.Friends = true
	if err := m.accept(ctx, tx, opts); !errors.Is(err, forbidden) {
		t.Fatalf("friends: %v", err)
	}
	m.Status = "active"
	if err := m.accept(ctx, tx, opts); err != nil {
		t.Fatalf("already active: %v", err)
	}
	m.Status = "final"
	m.Friends = false
	expectSafe(pool, 1, 2, true)
	pool.ExpectExec("UPDATE weekly_match_member SET continuation").WithArgs("id", int64(1), false).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectExec("UPDATE weekly_match SET status").WithArgs("id", "completed").WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectExec("UPDATE weekly_match_member SET reserved=false").WithArgs("id").WillReturnResult(pgxmock.NewResult("UPDATE", 2))
	if err := m.finish(ctx, tx, opts, false); err != nil {
		t.Fatalf("finish: %v", err)
	}
	expectSafe(pool, 1, 2, true)
	if err := m.play(ctx, tx, opts, input{Round: 0, Action: "unexpected"}); !errors.Is(err, invalid) {
		t.Fatalf("invalid action: %v", err)
	}
}

func TestAcceptMatchLocksChatBeforeActivation(t *testing.T) {
	ctx, pool, tx := mockWeeklyTx(t)
	future := time.Now().Add(time.Hour)
	opts := &options{flags: domain.OnlineConfSnapshot{Flags: map[string]domain.OnlineConfFlagSnapshot{"settings": {Rollout: 100}}}, values: map[string]int{"duration_days": 7, "final_completion_hours": 72}}
	m := match{ID: "id", Status: "pending", Me: 1, Peer: 2, Expires: future}
	expectSafe(pool, 1, 2, true)
	pool.ExpectExec("UPDATE weekly_match_member SET accepted=true").WithArgs("id", int64(1)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectQuery("SELECT bool_and").WithArgs("id").WillReturnRows(pgxmock.NewRows([]string{"both"}).AddRow(true))
	pool.ExpectExec("SELECT pg_advisory_xact_lock\\(hashtextextended").WithArgs("private-chat:1:2").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	pool.ExpectQuery("SELECT cp1.chat_id").WithArgs(int64(1), int64(2)).WillReturnError(pgx.ErrNoRows)
	pool.ExpectQuery("INSERT INTO chat DEFAULT VALUES").WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(15)))
	pool.ExpectExec("INSERT INTO chat_profile").WithArgs([]int64{1, 2}, int64(15)).WillReturnResult(pgxmock.NewResult("INSERT", 2))
	pool.ExpectExec("UPDATE weekly_match SET status='active'").WithArgs("id", int64(15), 168, 240).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectExec("UPDATE matching_settings SET next_at").WithArgs(int64(1), int64(2)).WillReturnResult(pgxmock.NewResult("UPDATE", 2))
	if err := m.accept(ctx, tx, opts); err != nil {
		t.Fatal(err)
	}
}
