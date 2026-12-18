package social

import (
	"context"
	"fmt"
	"kvmm/internal/domain"
	"kvmm/internal/repository"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDecodeWeeklyAction(t *testing.T) {
	tests := []struct {
		name string
		body string
		ok   bool
	}{
		{"escaped emoji", `{"action":"answer","text":"` + strings.Repeat(`\ud83d\ude00`, 500) + `"}`, true},
		{"oversized body", `{"action":"answer","text":"` + strings.Repeat("x", 8192) + `"}`, false},
		{"oversized trailing whitespace", `{"action":"skip"}` + strings.Repeat(" ", 8192), false},
		{"second JSON value", `{"action":"skip"} {}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/profile/weekly", strings.NewReader(tt.body))
			var in input
			if err := decodeWeeklyAction(httptest.NewRecorder(), r, &in); (err == nil) != tt.ok {
				t.Fatalf("decodeWeeklyAction returned %v, want success=%v", err, tt.ok)
			}
		})
	}
}

func TestStreakAndBank(t *testing.T) {
	for _, c := range []struct {
		days           []int
		day, run, best int
	}{{nil, 1, 0, 0}, {[]int{1, 2}, 3, 2, 2}, {[]int{1, 2}, 4, 0, 2}, {[]int{1, 2, 4}, 4, 1, 2}} {
		if r, b := streak(c.days, c.day); r != c.run || b != c.best {
			t.Fatal(r, b)
		}
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(bank), "\n") {
		q := strings.Split(line, "|")
		if len(q) != 5 || seen[q[0]] {
			t.Fatal(line)
		}
		seen[q[0]] = true
	}
	if len(seen) < 60 {
		t.Fatal("bank too small")
	}
	if score(candidate{Interests: []string{"a"}}, candidate{Interests: []string{"a"}}) <= score(candidate{}, candidate{}) {
		t.Fatal("ranking")
	}
}

// Only run against a disposable migrated database. All fixture accounts are local to it.
func TestWeeklyPostgres(t *testing.T) {
	url := os.Getenv("WEEKLY_TEST_URL")
	if url == "" {
		t.Skip("requires WEEKLY_TEST_URL")
	}
	ctx := context.Background()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	db, e := repository.NewPool(ctx, url, nil, false)
	check(e)
	defer db.Close()
	var name string
	check(db.QueryRow(ctx, "SELECT current_database()").Scan(&name))
	if !strings.HasPrefix(name, "weekly_test_") {
		t.Fatal("use disposable weekly_test_* database")
	}
	s := New(db, nil)
	check(s.refresh(ctx))
	o := s.conf.Load()
	o.flags.Flags["settings"] = domain.OnlineConfFlagSnapshot{Rollout: 100}
	exec := func(q string, args ...any) { t.Helper(); _, err := db.Exec(ctx, q, args...); check(err) }
	exec("UPDATE matching_settings SET enabled=false")
	create := func(age int) int64 {
		var id int64
		check(db.QueryRow(ctx, `INSERT INTO profile(nickname,birthday,password_hash) VALUES($1,current_date-make_interval(years=>$2),'test') RETURNING id`, fmt.Sprint("tester", time.Now().UnixNano()), age).Scan(&id))
		v, err := s.settings(ctx, id, o)
		check(err)
		if v["matching"].(object)["enabled"] != false {
			t.Fatal("opt-in")
		}
		return id
	}
	a, b, kid := create(23), create(26), create(14)
	enable := func(id int64) error { return s.save(ctx, id, o, "matching", object{"enabled": true}) }
	check(enable(a))
	check(enable(b))
	if enable(kid) == nil {
		t.Fatal("minor")
	}
	exec("UPDATE profile SET birthday=DATE '1905-01-01' WHERE id=$1", kid)
	if err := enable(kid); err == nil || !strings.Contains(err.Error(), "не больше 120 лет") {
		t.Fatalf("out-of-range birthday: %v", err)
	}
	check(s.save(ctx, b, o, "privacy", object{"messages": "nobody", "birthday": "self", "requests": "nobody"}))
	exec("INSERT INTO profile_block VALUES($1,$2)", a, b)
	check(s.tick(ctx))
	get := func(id int64) object {
		t.Helper()
		out, err := s.weekly(ctx, id, o, "")
		check(err)
		m, _ := out["match"].(object)
		return m
	}
	if get(a) != nil {
		t.Fatal("blocked")
	}
	exec("DELETE FROM profile_block WHERE owner_id=$1", a)
	exec("UPDATE matching_settings SET next_at=now() WHERE enabled")
	check(s.tick(ctx))
	check(s.tick(ctx))
	card := get(a)
	if card == nil {
		t.Fatal("no offer")
	}
	mid := card["id"].(string)
	act := func(id int64, action string) error { return s.act(ctx, id, o, input{Action: action, ID: mid}) }
	if act(kid, "accept") == nil {
		t.Fatal("foreign")
	}
	check(act(a, "accept"))
	if get(a)["status"] != "pending" {
		t.Fatal("early chat")
	}
	done := make(chan error, 2)
	for range 2 {
		go func() { done <- act(b, "accept") }()
	}
	check(<-done)
	check(<-done)
	if get(a)["status"] != "active" || get(a)["friends"] != false {
		t.Fatal("unexpected state")
	}
	var room int64
	check(db.QueryRow(ctx, "SELECT chat_id FROM weekly_match WHERE id=$1", mid).Scan(&room))
	send := func(id int64) error {
		_, err := db.Exec(ctx, "INSERT INTO message(author_id,chat_id,message_text) VALUES($1,$2,'test')", id, room)
		return err
	}
	var editable string
	check(db.QueryRow(ctx, "INSERT INTO message(author_id,chat_id,message_text) VALUES($1,$2,'original') RETURNING uid::text", a, room).Scan(&editable))
	if err := s.note(ctx, b, input{Action: "edit", Target: "message", ID: editable, Text: "foreign"}); err != forbidden {
		t.Fatalf("editing another user's message: %v", err)
	}
	if err := s.note(ctx, kid, input{Action: "edit", Target: "message", ID: editable, Text: "foreign"}); err != forbidden {
		t.Fatalf("editing outside the chat: %v", err)
	}
	if err := s.note(ctx, a, input{Action: "edit", Target: "note", ID: editable, Text: "wrong target"}); err != forbidden {
		t.Fatalf("ordinary message as note: %v", err)
	}
	var broadcast bool
	s.SetMessageEditedNotifier(func(chatID int64, chatUID, messageUID, text string, updatedAt time.Time) {
		broadcast = chatID == room && chatUID != "" && messageUID == editable && text == "updated" && !updatedAt.IsZero()
	})
	check(s.note(ctx, a, input{Action: "edit", Target: "message", ID: editable, Text: "updated"}))
	if !broadcast {
		t.Fatal("edit was not broadcast")
	}
	if err := s.note(ctx, b, input{Action: "delete", Target: "message", ID: editable}); err != forbidden {
		t.Fatalf("deleting another user's message: %v", err)
	}
	if err := s.note(ctx, kid, input{Action: "delete", Target: "message", ID: editable}); err != forbidden {
		t.Fatalf("deleting outside the chat: %v", err)
	}
	if err := s.note(ctx, a, input{Action: "delete", Target: "note", ID: editable}); err != forbidden {
		t.Fatalf("deleting ordinary message as note: %v", err)
	}
	deletedBroadcast := false
	s.SetMessageDeletedNotifier(func(chatID int64, chatUID, messageUID string, deletedAt time.Time) {
		deletedBroadcast = chatID == room && chatUID != "" && messageUID == editable && !deletedAt.IsZero()
	})
	check(s.note(ctx, a, input{Action: "delete", Target: "message", ID: editable}))
	if !deletedBroadcast {
		t.Fatal("deletion was not broadcast")
	}
	var deleted bool
	check(db.QueryRow(ctx, "SELECT deleted_at IS NOT NULL FROM message WHERE uid=$1", editable).Scan(&deleted))
	if !deleted {
		t.Fatal("message was not deleted")
	}
	if err := s.note(ctx, a, input{Action: "delete", Target: "message", ID: editable}); err != forbidden {
		t.Fatalf("repeated deletion: %v", err)
	}
	check(send(a))
	if get(a)["streak"] != 0 {
		t.Fatal("early activity")
	}
	check(send(b))
	check(send(a))
	exec("UPDATE message SET deleted_at=now() WHERE chat_id=$1", room)
	if get(a)["streak"] != 1 {
		t.Fatal("lost activity")
	}
	answer := input{ID: mid, Action: "answer", Round: 1, Text: "чтение", Answers: []int{1}}
	get(a)
	exec("UPDATE weekly_question SET format='text' WHERE match_id=$1 AND round_no=1", mid)
	for _, invalidText := range []string{" \n ", strings.Repeat("я", 501), "текст\x00"} {
		badAnswer := answer
		badAnswer.Text = invalidText
		if err := s.act(ctx, a, o, badAnswer); err != invalid {
			t.Fatalf("invalid daily answer accepted or returned unexpected error: %v", err)
		}
	}
	answer.Text = strings.Repeat("я", 500)
	check(s.act(ctx, a, o, answer))
	if get(b)["daily"].(object)["peer"] != nil || s.act(ctx, a, o, answer) == nil {
		t.Fatal("daily leak or replay")
	}
	answer.Text = "хоккей"
	answer.Answers = []int{2}
	check(s.act(ctx, b, o, answer))
	if get(a)["daily"].(object)["stage"] != "results" {
		t.Fatal("daily")
	}
	exec("UPDATE weekly_match SET started_at=started_at-interval '1 day',ends_at=ends_at-interval '1 day' WHERE id=$1", mid)
	check(s.act(ctx, a, o, input{Action: "skip", Round: 2, ID: mid}))
	if get(b)["daily"].(object)["stage"] != "skipped" {
		t.Fatal("daily skip not visible to the other participant")
	}
	check(send(b))
	if get(a)["xp"] != 10 {
		t.Fatal("duplicate reward")
	}
	exec("UPDATE weekly_match SET started_at=now()-interval '7 days',ends_at=now()-interval '1 second',final_until=now()+interval '72 hours' WHERE id=$1", mid)
	check(s.tick(ctx))
	if send(a) == nil {
		t.Fatal("expired permission")
	}
	check(act(a, "start"))
	submit := func(id int64, guess bool) error {
		return s.act(ctx, id, o, input{ID: mid, Action: "submit", Guess: guess, Answers: []int{1, 2, 3, 4, 0, 1, 2, 3, 4, 1}})
	}
	check(submit(a, false))
	if submit(a, false) == nil || submit(a, true) == nil {
		t.Fatal("stage bypass")
	}
	check(submit(b, false))
	check(submit(a, true))
	if get(b)["game"].(game).Questions[0].Reveal != nil {
		t.Fatal("early reveal")
	}
	check(submit(b, true))
	g := get(a)["game"].(game)
	if g.Hits != 18 || g.Total != 18 || get(a)["xp"] != 130 {
		t.Fatal(g.Hits, g.Total, get(a)["xp"])
	}
	check(act(a, "friend"))
	if get(a)["friends"] != false {
		t.Fatal("unilateral friendship")
	}
	check(act(b, "friend"))
	if get(a) != nil {
		t.Fatal("slot not released")
	}
	var friends bool
	check(db.QueryRow(ctx, "SELECT are_friends($1,$2)", a, b).Scan(&friends))
	if !friends {
		t.Fatal("friendship")
	}
	verifyVisibility(t, s, a, b, kid)
	var au, bu string
	check(db.QueryRow(ctx, "SELECT (SELECT uid::text FROM profile WHERE id=$1),(SELECT uid::text FROM profile WHERE id=$2)", a, b).Scan(&au, &bu))
	chats := repository.NewChatRepository(db)
	messages := repository.NewMessageRepository(db)
	results := make(chan domain.Chat, 2)
	for range 2 {
		go func() { c, e := chats.CreateByUUID(ctx, a, au); results <- c; done <- e }()
	}
	saved, again := <-results, <-results
	check(<-done)
	check(<-done)
	if saved.ID != again.ID || len(saved.Participants) != 1 || chats.IsParticipantByUUID(ctx, saved.UID, b) == nil {
		t.Fatal("saved isolation")
	}
	if _, err := db.Exec(ctx, "INSERT INTO chat_profile(chat_id,profile_id) VALUES($1,$2)", saved.ID, b); err == nil {
		t.Fatal("joined foreign saved room")
	}
	text := "note"
	msg, err := messages.CreateByUUID(ctx, repository.CreateMessageByUUIDParams{ChatUID: saved.UID, AuthorID: a, MessageText: &text})
	check(err)
	note := input{Action: "edit", ID: msg.UID, Text: "edit"}
	if s.note(ctx, b, note) == nil {
		t.Fatal("foreign edit")
	}
	check(s.note(ctx, a, note))
	note.Action = "delete"
	check(s.note(ctx, a, note))
	var post string
	check(db.QueryRow(ctx, "INSERT INTO post(author_profile_id,post_text) VALUES($1,'original') RETURNING uid::text", b).Scan(&post))
	check(s.note(ctx, a, input{ID: post, Action: "save"}))
	history, err := messages.ListMessagesByUUID(ctx, saved.UID, "", 10)
	check(err)
	if len(history.Messages) != 1 || history.Messages[0].SavedPost == nil || history.Messages[0].SavedPost.Text != "original" {
		t.Fatal("saved post", history)
	}
	check(s.safety(ctx, a, o, input{Action: "block", Target: "profile", ID: bu}))
	if send(a) == nil || send(b) == nil {
		t.Fatal("blocked messages")
	}
	if _, err = chats.CreateByUUID(ctx, b, au); err == nil {
		t.Fatal("blocked chat")
	}
	if _, err = db.Exec(ctx, "INSERT INTO profile_relationship(profile_id_master,profile_id_slave,relationships_status,relationships_type) VALUES($1,$2,'request','friendship')", b, a); err == nil {
		t.Fatal("blocked request")
	}
	check(s.act(ctx, a, o, input{Action: "unblock", ID: bu}))
	check(db.QueryRow(ctx, "SELECT are_friends($1,$2)", a, b).Scan(&friends))
	if friends {
		t.Fatal("friendship resurrected")
	}
	// Each scenario has an independent pair and does not rely on clock sleeps.
	for _, scenario := range []string{"pending-block", "decline", "expire", "cancel", "block", "finish", "timeout", "final-block", "early-friends", "disabled"} {
		exec("UPDATE matching_settings SET enabled=false WHERE enabled")
		a, b = create(28), create(29)
		check(enable(a))
		check(enable(b))
		check(s.save(ctx, b, o, "privacy", object{"messages": "nobody"}))
		check(s.tick(ctx))
		mid = get(a)["id"].(string)
		check(act(a, "accept"))
		switch scenario {
		case "pending-block":
			check(act(a, "block"))
		case "decline":
			check(act(b, "decline"))
		case "expire":
			exec("UPDATE weekly_match SET created_at=now()-interval '25 hours',expires_at=now()-interval '1 hour' WHERE id=$1", mid)
			check(s.tick(ctx))
		default:
			check(act(b, "accept"))
			check(db.QueryRow(ctx, "SELECT chat_id FROM weekly_match WHERE id=$1", mid).Scan(&room))
			check(s.save(ctx, a, o, "matching", object{"enabled": false}))
			check(send(a))
			switch scenario {
			case "disabled":
				f := o.flags.Flags["settings"]
				delete(o.flags.Flags, "settings")
				if get(a)["game"] != nil || get(a)["status"] != "active" {
					t.Fatal("disabled rollout")
				}
				check(act(a, "cancel"))
				o.flags.Flags["settings"] = f
			case "block", "cancel":
				check(s.act(ctx, a, o, input{ID: mid, Action: "answer", Round: 1, Text: "тест", Answers: []int{1}}))
				check(act(a, scenario))
				if err := s.act(ctx, b, o, input{ID: mid, Action: "answer", Round: 1, Text: "тест", Answers: []int{1}}); err == nil {
					t.Fatal("daily answer accepted after closure", scenario)
				}
			default:
				if scenario == "early-friends" {
					exec("INSERT INTO profile_relationship(profile_id_master,profile_id_slave,relationships_status,relationships_type) VALUES($1,$2,'accepted','friendship')", a, b)
				}
				exec("UPDATE weekly_match SET started_at=now()-interval '7 days',ends_at=now()-interval '1 second' WHERE id=$1", mid)
				check(s.tick(ctx))
				if scenario == "timeout" || scenario == "finish" || scenario == "final-block" {
					check(act(a, "start"))
					check(submit(a, false))
					if get(a)["game"].(game).Stage != "wait_self" {
						t.Fatal("final should wait for the other participant", scenario)
					}
				}
				if scenario == "timeout" {
					exec("UPDATE weekly_match SET started_at=now()-interval '11 days',ends_at=now()-interval '4 days',final_until=now()-interval '1 hour' WHERE id=$1", mid)
					check(s.tick(ctx))
				} else if scenario == "final-block" {
					check(act(b, "block"))
				} else {
					check(act(a, "finish"))
				}
				if submit(b, false) == nil {
					t.Fatal("final answer accepted after closure", scenario)
				}
				var finalXP int
				check(db.QueryRow(ctx, "SELECT count(*) FROM weekly_match_xp WHERE match_id=$1 AND event_key='game:0'", mid).Scan(&finalXP))
				if finalXP != 0 {
					t.Fatal("unfinished final awarded XP", scenario)
				}
			}
			if send(a) == nil {
				t.Fatal("permission leak", scenario)
			}
		}
		if get(a) != nil || get(b) != nil {
			t.Fatal("reserved slot", scenario)
		}
		check(db.QueryRow(ctx, "SELECT are_friends($1,$2)", a, b).Scan(&friends))
		if friends != (scenario == "early-friends") {
			t.Fatal("friendship changed", scenario)
		}
	}
}
