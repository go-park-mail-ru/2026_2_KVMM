package social

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"kvmm/internal/repository"
)

// TestWeeklyJourney runs against a disposable migrated PostgreSQL database.
func TestWeeklyJourney(t *testing.T) {
	dsn := os.Getenv("WEEKLY_TEST_DB")
	if dsn == "" {
		t.Skip("WEEKLY_TEST_DB is unset")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if pool.Config().ConnConfig.Database != "weekly_review_test" {
		t.Fatal("expected the dedicated weekly_review_test database")
	}
	// All service transactions are savepoints under this test transaction.
	db, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Rollback(ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO profile(nickname,birthday,password_hash) VALUES ('mira_demo','2000-01-01',''),('alex_demo','2000-02-01','')")
	var a, b int64
	if err := db.QueryRow(ctx, "SELECT min(id),max(id) FROM profile WHERE nickname IN ('mira_demo','alex_demo')").Scan(&a, &b); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO profile_interest(profile_id,interest_name) VALUES ($1,'Кино'),($2,'Кино')", a, b)
	s := New(repository.NewSocialRepository(db), nil, nil)
	o := enabledSettings()
	o.values = defaults
	s.conf.Store(o)
	for _, id := range []int64{a, b} {
		if err := s.save(ctx, id, o, "matching", object{"enabled": true, "games_enabled": false}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.tick(ctx); err != nil {
		t.Fatal(err)
	}
	var mid string
	read := func(id int64, tag string) object {
		t.Helper()
		out, err := s.weekly(ctx, id, o, mid)
		if err != nil {
			t.Fatal(tag, err)
		}
		m, ok := out["match"].(object)
		if !ok {
			t.Fatal(tag, "missing match")
		}
		if tag != "" {
			data, _ := json.Marshal(m)
			t.Logf("%s %s", tag, data)
		}
		return m
	}
	act := func(id int64, in input) {
		t.Helper()
		in.ID = mid
		if err := s.act(ctx, id, o, in); err != nil {
			t.Fatal(in.Action, in.Round, err)
		}
	}
	mid = read(a, "offer")["id"].(string)
	act(a, input{Action: "accept"})
	read(a, "waiting")
	act(b, input{Action: "accept"})
	for day := 1; day <= 7; day++ {
		exec("UPDATE weekly_match SET started_at=now()-make_interval(hours=>$2),ends_at=now()+make_interval(hours=>168-$2),final_until=now()+make_interval(hours=>240-$2) WHERE id=$1", mid, (day-1)*24+1)
		exec("INSERT INTO message(chat_id,author_id,message_text) SELECT chat_id, $2, 'Привет' FROM weekly_match WHERE id=$1", mid, a)
		exec("INSERT INTO message(chat_id,author_id,message_text) SELECT chat_id, $2, 'Привет' FROM weekly_match WHERE id=$1", mid, b)
		tag := "day" + string(rune('0'+day))
		m := read(a, tag)
		if m["day"] != day || m["streak"] != day {
			t.Fatal(tag, "incorrect day or streak")
		}
		if day == 7 {
			if m["daily"] != nil || m["game"] != nil {
				t.Fatal("day seven must be free")
			}
			break
		}
		q := m["daily"].(dailyView).Question
		if read(b, "")["daily"].(dailyView).Question.Prompt != q.Prompt {
			t.Fatal("different prompts")
		}
		answer := input{Action: "answer", Round: day, Text: "Люблю кино и прогулки", Answers: []int{1}}
		if q.Format == "multi" {
			answer.Answers = []int{1, 2}
		}
		act(a, answer)
		if read(a, tag+"wait")["daily"].(dailyView).Stage != "waiting" || read(b, "")["daily"].(dailyView).Peer != "" {
			t.Fatal("answer disclosed before both replied")
		}
		if day == 4 {
			act(b, input{Action: "skip", Round: day})
			if read(a, tag+"skip")["daily"].(dailyView).Stage != "skipped" {
				t.Fatal("skip")
			}
			continue
		}
		act(b, answer)
		if read(a, tag+"result")["daily"].(dailyView).Stage != "results" {
			t.Fatal("missing answers")
		}
	}
	exec("UPDATE weekly_match SET started_at=now()-interval '168 hours 1 minute',ends_at=now()-interval '1 minute',final_until=now()+interval '71 hours 59 minutes' WHERE id=$1", mid)
	if err := s.tick(ctx); err != nil {
		t.Fatal(err)
	}
	if m := read(a, "final"); m["duration"] != 7 || m["day"] != 7 || m["xp"] != 50 || m["tasks"] != 5 {
		t.Fatal("wrong number of days, XP or completed questions")
	}
	act(a, input{Action: "start"})
	g := read(a, "self")["game"].(game)
	if len(g.Questions) != 10 {
		t.Fatal("wrong question count")
	}
	answer := input{Action: "submit", Answers: []int{1, 1, 1, 1, 1, 1, 1, 1, 1, 1}}
	act(a, answer)
	read(a, "waitself")
	act(b, answer)
	read(a, "guess")
	answer.Guess = true
	act(a, answer)
	read(a, "waitresults")
	act(b, answer)
	m := read(a, "results")
	if m["game"].(game).Hits != 20 || m["xp"] != 180 {
		t.Fatal("wrong final score")
	}
	act(a, input{Action: "friend"})
	act(b, input{Action: "friend"})
	if m := read(a, "history"); m["status"] != "completed" || m["friends"] != true || m["duration"] != 7 {
		t.Fatal("missing friendship")
	}
}
