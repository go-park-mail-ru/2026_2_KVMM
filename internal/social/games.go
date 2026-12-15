package social

import (
	"context"
	_ "embed"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math/rand/v2"
	"strings"
	"time"
)

//go:embed questions.txt
var bank string
var daily = []string{
	"Расскажите о песне, которая поднимает настроение.",
	"Придумайте маршрут идеальной прогулки.",
	"Обменяйтесь забавными историями из детства.",
	"Посоветуйте друг другу игру или книгу.",
	"Расскажите по одному неожиданному научному факту.",
	"Придумайте название для вашей команды.",
	"Вспомните самый интересный момент этой недели.",
}

type question struct {
	Prompt  string   `json:"prompt"`
	Choices []string `json:"choices"`
	Reveal  []int    `json:"reveal,omitempty"`
}
type game struct {
	Round     int        `json:"round"`
	Questions []question `json:"questions"`
	Stage     string     `json:"stage"`
	Hits      int        `json:"hits"`
	Total     int        `json:"total"`
}

func (m match) game(ctx context.Context, tx pgx.Tx, round int) (game, error) {
	g := game{Round: round, Stage: "start"}
	rows, e := tx.Query(ctx, `SELECT prompt,ARRAY(SELECT label FROM weekly_option o WHERE (o.match_id,o.round_no,o.position)=(q.match_id,q.round_no,q.position) ORDER BY choice),
 ARRAY(SELECT coalesce(choice,0)::int FROM weekly_answer a WHERE (a.match_id,a.round_no,a.position)=(q.match_id,q.round_no,q.position)
 ORDER BY guess,profile_id<>$3)
 FROM weekly_question q WHERE match_id=$1 AND round_no=$2 ORDER BY position`, m.ID, round, m.Me)
	if e != nil {
		return g, e
	}
	defer rows.Close()
	for rows.Next() {
		var q question
		var answers []int
		if e = rows.Scan(&q.Prompt, &q.Choices, &answers); e != nil {
			return g, e
		}
		if len(answers) == 4 {
			q.Reveal = answers
			for i := 0; i < 2; i++ {
				if answers[i] != 0 && answers[3-i] != 0 {
					g.Total++
					if answers[i] == answers[3-i] {
						g.Hits++
					}
				}
			}
		}
		g.Questions = append(g.Questions, q)
	}
	if e = rows.Err(); e != nil || len(g.Questions) == 0 {
		return g, e
	}
	var self, guess int
	var mine, predicted bool
	e = tx.QueryRow(ctx, `SELECT count(DISTINCT profile_id) FILTER(WHERE NOT guess),count(DISTINCT profile_id) FILTER(WHERE guess),
 count(*) FILTER(WHERE profile_id=$3 AND NOT guess)>0,count(*) FILTER(WHERE profile_id=$3 AND guess)>0
 FROM weekly_answer WHERE match_id=$1 AND round_no=$2`, m.ID, round, m.Me).Scan(&self, &guess, &mine, &predicted)
	switch {
	case guess == 2:
		g.Stage = "results"
	case predicted:
		g.Stage = "wait_results"
	case self == 2:
		g.Stage = "guess"
	case mine:
		g.Stage = "wait_self"
	default:
		g.Stage = "self"
	}
	return g, e
}
func (m match) available(o *options, round int) bool {
	if !m.BothGames || !o.pair(m.Me, m.Peer, "weekly_match_enabled") {
		return false
	}
	if round == 0 {
		return m.Status == "final" && time.Now().Before(*m.Final) && o.pair(m.Me, m.Peer, "weekly_match_final_game_enabled")
	}
	return m.Status == "active" && m.Day == round && round >= 1 && round <= m.Days && o.pair(m.Me, m.Peer, "weekly_match_daily_challenges_enabled")
}
func (m match) start(ctx context.Context, tx pgx.Tx, round, count int) error {
	rows, e := tx.Query(ctx, "SELECT prompt FROM weekly_question WHERE match_id=$1", m.ID)
	if e != nil {
		return e
	}
	used, e := pgx.CollectRows(rows, pgx.RowTo[string])
	if e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, p := range used {
		seen[p] = true
	}
	questions := strings.Split(strings.TrimSpace(bank), "\n")
	rand.Shuffle(len(questions), func(i, j int) { questions[i], questions[j] = questions[j], questions[i] })
	batch := &pgx.Batch{}
	pos := 0
	for _, line := range questions {
		parts := strings.Split(strings.TrimSpace(line), "|")
		if seen[parts[0]] {
			continue
		}
		pos++
		seen[parts[0]] = true
		batch.Queue("INSERT INTO weekly_question VALUES($1,$2,$3,$4)", m.ID, round, pos, parts[0])
		batch.Queue("INSERT INTO weekly_option SELECT $1,$2,$3,i,label FROM unnest($4::text[]) WITH ORDINALITY AS t(label,i)", m.ID, round, pos, parts[1:])
		if pos == count {
			break
		}
	}
	if pos != count {
		return stale
	}
	return tx.SendBatch(ctx, batch).Close()
}
func (m match) play(ctx context.Context, tx pgx.Tx, o *options, in input) error {
	round := in.Round
	if !m.available(o, round) || !m.safe(ctx, tx) {
		return forbidden
	}
	if in.Action == "task" {
		if round == 0 {
			return invalid
		}
		if _, e := tx.Exec(ctx, "INSERT INTO weekly_task VALUES($1,$2,$3) ON CONFLICT DO NOTHING", m.ID, m.Me, round); e != nil {
			return e
		}
		var both bool
		if e := tx.QueryRow(ctx, "SELECT count(*)=2 FROM weekly_task WHERE match_id=$1 AND day_number=$2", m.ID, round).Scan(&both); e != nil || !both {
			return e
		}
		return award(ctx, tx, m.ID, fmt.Sprint("task:", round), o.values["daily_challenge_xp"])
	}
	g, e := m.game(ctx, tx, round)
	if e != nil {
		return e
	}
	if in.Action == "start" {
		if g.Stage != "start" {
			return nil
		}
		count := 1
		if round == 0 {
			count = o.values["final_question_count"]
		}
		return m.start(ctx, tx, round, count)
	}
	if (g.Stage != "self" && g.Stage != "guess") || (g.Stage == "guess") != in.Guess || len(in.Answers) != len(g.Questions) {
		return stale
	}
	for i, n := range in.Answers {
		if n < 0 || n > 4 {
			return invalid
		}
		if _, e = tx.Exec(ctx, `INSERT INTO weekly_answer VALUES($1,$2,$3,$4,$5,NULLIF($6::smallint,0))`, m.ID, m.Me, round, i+1, in.Guess, n); e != nil {
			return e
		}
	}
	g, e = m.game(ctx, tx, round)
	if e != nil || g.Stage != "results" {
		return e
	}
	base := o.values["minigame_xp"]
	if round == 0 {
		base = o.values["final_completion_xp"]
	}
	return award(ctx, tx, m.ID, fmt.Sprint("game:", round), base+g.Hits*o.values["correct_answer_xp"])
}
