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

func enabledSettings() *options {
	return &options{flags: domain.OnlineConfSnapshot{Flags: map[string]domain.OnlineConfFlagSnapshot{"settings": {Rollout: 100}, "snow_enabled": {Rollout: 100}}}, values: map[string]int{"rematch_cooldown_hours": 12}}
}
func expectSettingsInit(pool pgxmock.PgxPoolIface, id int64) {
	for _, table := range []string{"profile_settings", "profile_privacy", "notification_settings", "matching_settings"} {
		pool.ExpectExec("INSERT INTO " + table).WithArgs(id).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	}
}
func TestSaveSettingsValidation(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := New(repository.NewSocialRepository(pool), nil, repository.NewSocialMessageRepository(pool))
	o := enabledSettings()
	for _, tc := range []struct {
		section string
		changes object
	}{{"unknown", object{"theme": "dark"}}, {"general", object{}}, {"general", object{"unknown": true}}, {"general", object{"theme": "invalid"}}, {"general", object{"animations_enabled": "yes"}}, {"general", object{"timezone": "Local"}}, {"general", object{"timezone": "invalid/timezone"}}, {"privacy", object{"messages": "self"}}} {
		if err := s.save(ctx, 1, o, tc.section, tc.changes); !errors.Is(err, invalid) {
			t.Fatalf("%s %v: %v", tc.section, tc.changes, err)
		}
	}
	if err := s.save(ctx, 1, &options{}, "general", object{"theme": "dark"}); !errors.Is(err, forbidden) {
		t.Fatalf("disabled=%v", err)
	}
	noSnow := enabledSettings()
	delete(noSnow.flags.Flags, "snow_enabled")
	if err := s.save(ctx, 1, noSnow, "general", object{"seasonal_effects": true}); !errors.Is(err, forbidden) {
		t.Fatalf("snow=%v", err)
	}
	pool.ExpectBegin()
	expectSettingsInit(pool, 1)
	pool.ExpectExec("UPDATE profile_settings SET").WithArgs(int64(1), "dark").WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectCommit()
	if err := s.save(ctx, 1, o, "general", object{"theme": "dark"}); err != nil {
		t.Fatalf("save=%v", err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestEditAndDeleteMessages(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := New(repository.NewSocialRepository(pool), nil, repository.NewSocialMessageRepository(pool))
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	now := time.Now()
	var edited, deleted bool
	s.SetMessageEditedNotifier(func(chatID int64, chatUID, messageUID, text string, _ time.Time) {
		edited = chatID == 3 && chatUID == "chat" && messageUID == uid && text == "hello"
	})
	s.SetMessageDeletedNotifier(func(chatID int64, chatUID, messageUID string, _ time.Time) {
		deleted = chatID == 3 && chatUID == "chat" && messageUID == uid
	})
	for _, in := range []input{{Action: "edit", ID: "bad", Text: "x"}, {Action: "edit", ID: uid, Text: " "}, {Action: "edit", ID: uid, Text: "ok", Target: "other"}, {Action: "delete", ID: uid, Target: "other"}, {Action: "unknown", ID: uid}} {
		if err := s.note(ctx, 7, in); !errors.Is(err, invalid) {
			t.Fatalf("invalid=%+v err=%v", in, err)
		}
	}
	pool.ExpectQuery("UPDATE message m SET message_text").WithArgs(uid, int64(7), "hello", "message").WillReturnRows(pgxmock.NewRows([]string{"chat_id", "chat_uid", "updated_at"}).AddRow(int64(3), "chat", now))
	if err := s.note(ctx, 7, input{Action: "edit", ID: uid, Target: "message", Text: " hello "}); err != nil || !edited {
		t.Fatalf("edit=%v notified=%v", err, edited)
	}
	pool.ExpectQuery("UPDATE message m SET deleted_at").WithArgs(uid, int64(7), "message").WillReturnRows(pgxmock.NewRows([]string{"chat_id", "chat_uid", "deleted_at"}).AddRow(int64(3), "chat", now))
	if err := s.note(ctx, 7, input{Action: "delete", ID: uid, Target: "message"}); err != nil || !deleted {
		t.Fatalf("delete=%v notified=%v", err, deleted)
	}
	pool.ExpectQuery("UPDATE message m SET deleted_at").WithArgs(uid, int64(7), "note").WillReturnError(pgx.ErrNoRows)
	if err := s.note(ctx, 7, input{Action: "delete", ID: uid, Target: "note"}); !errors.Is(err, forbidden) {
		t.Fatalf("missing=%v", err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsReadAndScheduling(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := New(repository.NewSocialRepository(pool), nil, repository.NewSocialMessageRepository(pool))
	o := enabledSettings()
	o.values["max_offers_per_week"] = 3
	s.conf.Store(o)
	pool.ExpectBegin()
	expectSettingsInit(pool, 1)
	pool.ExpectQuery("SELECT jsonb_build_object").WithArgs(int64(1)).WillReturnRows(pgxmock.NewRows([]string{"settings"}).AddRow(map[string]any{"general": map[string]any{"theme": "dark"}, "catalog": []any{"go"}}))
	pool.ExpectCommit()
	result, err := s.settings(ctx, 1, o)
	if err != nil || result["general"] == nil {
		t.Fatalf("settings=%v err=%v", result, err)
	}
	pool.ExpectBegin()
	pool.ExpectQuery("SELECT pg_try_advisory_xact_lock").WillReturnRows(pgxmock.NewRows([]string{"locked"}).AddRow(true))
	pool.ExpectQuery("SELECT id::text FROM weekly_match").WillReturnRows(pgxmock.NewRows([]string{"id"}))
	pool.ExpectExec("UPDATE matching_settings SET next_at").WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	pool.ExpectQuery("SELECT m.profile_id,mode,goal,pace").WithArgs(3).WillReturnRows(pgxmock.NewRows([]string{"id", "mode", "goal", "pace", "wait", "recent", "interests"}))
	pool.ExpectCommit()
	if err = s.tick(ctx); err != nil {
		t.Fatalf("empty scheduler: %v", err)
	}
	pool.ExpectBegin()
	pool.ExpectQuery("SELECT pg_try_advisory_xact_lock").WillReturnRows(pgxmock.NewRows([]string{"locked"}).AddRow(false))
	pool.ExpectRollback()
	if err = s.tick(ctx); err != nil {
		t.Fatalf("locked scheduler: %v", err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestBlockProfile(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := New(repository.NewSocialRepository(pool), nil, repository.NewSocialMessageRepository(pool))
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	if err := s.safety(ctx, 1, enabledSettings(), input{Action: "block", Target: "profile", ID: "bad"}); !errors.Is(err, invalid) {
		t.Fatalf("invalid=%v", err)
	}
	pool.ExpectBegin()
	pool.ExpectQuery("SELECT id FROM profile WHERE uid").WithArgs(uid).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(2)))
	pool.ExpectExec("SELECT pg_advisory_xact_lock\\(79754,13\\)").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	pool.ExpectQuery("SELECT a.match_id::text").WithArgs(int64(1), int64(2)).WillReturnError(pgx.ErrNoRows)
	pool.ExpectExec("SELECT pg_advisory_xact_lock\\(hashtextextended").WithArgs("profile-relationship:1:2").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	pool.ExpectExec("SELECT pg_advisory_xact_lock\\(hashtextextended").WithArgs("private-chat:1:2").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	pool.ExpectExec("INSERT INTO profile_block").WithArgs(int64(1), int64(2)).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	pool.ExpectExec("UPDATE profile_relationship").WithArgs(int64(1), int64(2)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectCommit()
	if err := s.safety(ctx, 1, enabledSettings(), input{Action: "block", Target: "profile", ID: uid}); err != nil {
		t.Fatalf("block=%v", err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWeeklyActionRequestAndUnblock(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := New(repository.NewSocialRepository(pool), nil, repository.NewSocialMessageRepository(pool))
	o := enabledSettings()
	o.values["max_offers_per_week"] = 3
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	pool.ExpectBegin()
	pool.ExpectQuery("SELECT CASE").WithArgs(int64(1)).WillReturnRows(pgxmock.NewRows([]string{"message"}).AddRow(""))
	pool.ExpectExec("UPDATE matching_settings SET requested_at").WithArgs(int64(1), 3).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectCommit()
	if err = s.act(ctx, 1, o, input{Action: "request"}); err != nil {
		t.Fatalf("request=%v", err)
	}
	pool.ExpectBegin()
	pool.ExpectExec("DELETE FROM profile_block").WithArgs(int64(1), uid).WillReturnResult(pgxmock.NewResult("DELETE", 1))
	pool.ExpectCommit()
	if err = s.act(ctx, 1, o, input{Action: "unblock", ID: uid}); err != nil {
		t.Fatalf("unblock=%v", err)
	}
	pool.ExpectBegin()
	pool.ExpectRollback()
	if err = s.act(ctx, 1, o, input{Action: "unblock", ID: "bad"}); !errors.Is(err, invalid) {
		t.Fatalf("invalid=%v", err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWeeklyActionDeclineAndUnknown(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := New(repository.NewSocialRepository(pool), nil, repository.NewSocialMessageRepository(pool))
	o := enabledSettings()
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	var cont *bool
	var date *time.Time
	matchRow := func() *pgxmock.Rows {
		return pgxmock.NewRows([]string{"status", "me", "peer", "accepted", "continuation", "games", "friends", "expires", "start", "end", "final", "chat", "day", "days"}).AddRow("pending", int64(1), int64(2), false, cont, false, false, time.Now().Add(time.Hour), date, date, date, "", 0, 0)
	}
	pool.ExpectBegin()
	pool.ExpectQuery("SELECT w.status,a.profile_id").WithArgs(uid, int64(1)).WillReturnRows(matchRow())
	pool.ExpectExec("UPDATE weekly_match SET status").WithArgs(uid, "declined").WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectExec("UPDATE weekly_match_member SET reserved=false").WithArgs(uid).WillReturnResult(pgxmock.NewResult("UPDATE", 2))
	pool.ExpectExec("UPDATE matching_settings SET next_at").WithArgs(int64(1), int64(2), 12).WillReturnResult(pgxmock.NewResult("UPDATE", 2))
	pool.ExpectCommit()
	if err = s.act(ctx, 1, o, input{Action: "decline", ID: uid}); err != nil {
		t.Fatalf("decline=%v", err)
	}
	pool.ExpectBegin()
	pool.ExpectQuery("SELECT w.status,a.profile_id").WithArgs(uid, int64(1)).WillReturnRows(matchRow())
	pool.ExpectRollback()
	if err = s.act(ctx, 1, o, input{Action: "unknown", ID: uid}); !errors.Is(err, invalid) {
		t.Fatalf("unknown=%v", err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBlockProfileRollsBackOnFailure(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := New(repository.NewSocialRepository(pool), nil, repository.NewSocialMessageRepository(pool))
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	pool.ExpectBegin()
	pool.ExpectQuery("SELECT id FROM profile WHERE uid").WithArgs(uid).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(2)))
	pool.ExpectExec("SELECT pg_advisory_xact_lock\\(79754,13\\)").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	pool.ExpectQuery("SELECT a.match_id::text").WithArgs(int64(1), int64(2)).WillReturnError(pgx.ErrNoRows)
	pool.ExpectExec("SELECT pg_advisory_xact_lock\\(hashtextextended").WithArgs("profile-relationship:1:2").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	pool.ExpectExec("SELECT pg_advisory_xact_lock\\(hashtextextended").WithArgs("private-chat:1:2").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	pool.ExpectExec("INSERT INTO profile_block").WithArgs(int64(1), int64(2)).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	failure := errors.New("write failed")
	pool.ExpectExec("UPDATE profile_relationship").WithArgs(int64(1), int64(2)).WillReturnError(failure)
	pool.ExpectRollback()
	if err = s.safety(ctx, 1, enabledSettings(), input{Action: "block", Target: "profile", ID: uid}); !errors.Is(err, failure) {
		t.Fatalf("error=%v", err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
