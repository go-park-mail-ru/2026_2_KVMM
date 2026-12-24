package social

import (
	"context"
	_ "embed"
	"fmt"
	"kvmm/internal/domain"
	"math/rand/v2"
	"strings"
	"time"
)

//go:embed questions.txt
var bank string

type question struct {
	Format  string   `json:"format"`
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

func (m match) game(ctx context.Context, tx domain.SocialTransaction, round int) (game, error) {
	g := game{Round: round, Stage: "start", Questions: []question{}}
	rows, e := tx.GameQuestions(ctx, m.ID, round, m.Me)
	if e != nil {
		return g, e
	}
	if len(rows) == 0 {
		return g, nil
	}
	progress, e := tx.GameProgress(ctx, m.ID, round, m.Me)
	if e != nil {
		return g, e
	}
	for _, row := range rows {
		q := question{Prompt: row.Prompt, Format: row.Format, Choices: row.Choices}
		answers := row.Answers
		if progress.Guess == 2 && len(answers) == 4 {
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
	switch {
	case progress.Guess == 2:
		g.Stage = "results"
	case progress.Predicted:
		g.Stage = "wait_results"
	case progress.Self == 2:
		g.Stage = "guess"
	case progress.Mine:
		g.Stage = "wait_self"
	default:
		g.Stage = "self"
	}
	return g, nil
}
func (m match) available(o *options, round int) bool {
	if !o.pair(m.Me, m.Peer, "settings") {
		return false
	}
	if round == 0 {
		return m.Status == "final" && m.Final != nil && time.Now().Before(*m.Final)
	}
	return round >= 1 && round <= 6 && round < m.Days && m.Status == "active" &&
		m.End != nil && time.Now().Before(*m.End) && m.Day == round
}
func (m match) start(ctx context.Context, tx domain.SocialTransaction, round, count int) error {
	used, e := tx.UsedQuestions(ctx, m.ID)
	if e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, p := range used {
		seen[p] = true
	}
	questions := strings.Split(strings.TrimSpace(bank), "\n")
	rand.Shuffle(len(questions), func(i, j int) { questions[i], questions[j] = questions[j], questions[i] })
	var selected []domain.SocialQuestionInsert
	pos := 0
	for _, line := range questions {
		parts := strings.Split(strings.TrimSpace(line), "|")
		if seen[parts[0]] {
			continue
		}
		pos++
		seen[parts[0]] = true
		selected = append(selected, domain.SocialQuestionInsert{Prompt: parts[0], Choices: parts[1:]})
		if pos == count {
			break
		}
	}
	if pos != count {
		return stale
	}
	return tx.InsertQuestions(ctx, m.ID, round, selected)
}
func (m match) play(ctx context.Context, tx domain.SocialTransaction, o *options, in input) error {
	round := in.Round
	if !m.available(o, round) || !m.safe(ctx, tx) {
		return forbidden
	}
	if round == 0 && in.Action != "start" && in.Action != "submit" {
		return invalid
	}
	if round > 0 {
		return m.answerDay(ctx, tx, o, in)
	}
	g, e := m.game(ctx, tx, round)
	if e != nil {
		return e
	}
	if in.Action == "start" {
		if g.Stage != "start" {
			return nil
		}
		return m.start(ctx, tx, round, o.values["final_question_count"])
	}
	if (g.Stage != "self" && g.Stage != "guess") || (g.Stage == "guess") != in.Guess || len(in.Answers) != len(g.Questions) {
		return stale
	}
	for i, n := range in.Answers {
		if n < 0 || n > len(g.Questions[i].Choices) {
			return invalid
		}
		if e = tx.InsertGameAnswer(ctx, m.ID, m.Me, round, i+1, in.Guess, n); e != nil {
			return e
		}
	}
	g, e = m.game(ctx, tx, round)
	if e != nil || g.Stage != "results" {
		return e
	}
	base := o.values["final_completion_xp"]
	return award(ctx, tx, m.ID, fmt.Sprint("game:", round), base+g.Hits*o.values["correct_answer_xp"])
}
