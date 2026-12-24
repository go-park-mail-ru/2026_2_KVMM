package social

import (
	"context"
	"fmt"
	"kvmm/internal/domain"
	"math/rand/v2"
	"strings"
)

var topics = [][]string{
	{"text|Что увлекает тебя настолько, что ты забываешь о времени?", "multi|Чем обычно занят свободный вечер?|Спорт|Творчество|Игры|Прогулки|Книги", "single|Какое занятие тебе сейчас ближе?|Мастерить|Наблюдать|Изучать|Выступать"},
	{"multi|Что ты чаще рекомендуешь друзьям?|Музыку|Игры|Сериалы|Подкасты|Книги", "text|Какой фильм ты можешь пересматривать много раз и почему?", "scale|Насколько тебе нравится искать новую музыку?"},
	{"scale|Насколько тебе близки спонтанные планы?", "single|Как ты обычно восстанавливаешь силы?|В тишине|В компании|В движении|За любимым делом", "text|Какая маленькая привычка делает твой день лучше?"},
	{"text|Какое приключение с друзьями до сих пор вызывает улыбку?", "single|О чём твои самые забавные истории?|Поездки|Животные|Учёба|Случайные встречи", "text|Какая случайность помогла тебе открыть новое увлечение?"},
	{"multi|Что тебе хочется попробовать?|Снять кино|Выучить язык|Сыграть на сцене|Собрать команду|Написать книгу", "text|Какое умение ты мечтаешь освоить?", "scale|Насколько тебе интересна жизнь в другом городе?"},
	{"multi|Что для тебя особенно важно в дружбе?|Юмор|Поддержка|Честность|Общие дела|Свобода", "text|Что для тебя значит быть хорошим другом?", "single|Как ты чаще всего поддерживаешь друзей?|Слушаю|Помогаю делом|Зову гулять|Отправляю что-то смешное"},
}

type dailyView struct {
	Question question `json:"question"`
	Stage    string   `json:"stage"`
	Mine     string   `json:"mine,omitempty"`
	Peer     string   `json:"peer,omitempty"`
	XP       int      `json:"xp,omitempty"`
}

func (m match) dailyQuestion(ctx context.Context, tx domain.SocialTransaction) (question, error) {
	if m.Day < 1 || m.Day > len(topics) {
		return question{}, stale
	}
	// Serialize the first read so both participants see the same question.
	if err := tx.LockMatch(ctx, m.ID); err != nil {
		return question{}, err
	}
	rows, err := tx.GameQuestions(ctx, m.ID, m.Day, m.Me)
	if err != nil {
		return question{}, err
	}
	if len(rows) > 0 {
		row := rows[0]
		return question{Prompt: row.Prompt, Format: row.Format, Choices: row.Choices}, nil
	}
	pool := topics[m.Day-1]
	p := strings.Split(pool[rand.IntN(len(pool))], "|")
	if p[0] == "scale" {
		p = append(p, "1", "2", "3", "4", "5")
	}
	q := question{Prompt: p[1], Format: p[0], Choices: p[2:]}
	return q, tx.InsertDailyQuestion(ctx, m.ID, m.Day, q.Prompt, q.Format, q.Choices)
}

func (m match) dayView(ctx context.Context, tx domain.SocialTransaction) (dailyView, error) {
	q, err := m.dailyQuestion(ctx, tx)
	if err != nil {
		return dailyView{}, err
	}
	answers, err := tx.DailyAnswers(ctx, m.ID, m.Day, m.Me, fmt.Sprint("task:", m.Day))
	if err != nil {
		return dailyView{}, err
	}
	out := dailyView{Question: q, Stage: "self"}
	mine, peer := answers.Mine, answers.Peer
	switch {
	case mine != nil && *mine == "" || peer != nil && *peer == "":
		out.Stage = "skipped"
	case mine != nil && peer != nil:
		out.Stage = "results"
		out.Mine, out.Peer, out.XP = *mine, *peer, answers.XP
	case mine != nil:
		out.Stage = "waiting"
	}
	return out, nil
}

func (m match) answerDay(ctx context.Context, tx domain.SocialTransaction, o *options, in input) error {
	if in.Guess || in.Action != "answer" && in.Action != "skip" {
		return invalid
	}
	view, e := m.dayView(ctx, tx)
	if e != nil {
		return e
	}
	if view.Stage != "self" {
		return stale
	}
	q := view.Question
	value := ""
	if in.Action == "answer" {
		if q.Format == "text" {
			value = strings.TrimSpace(in.Text)
		} else {
			if q.Format != "multi" && len(in.Answers) != 1 {
				return invalid
			}
			seen := map[int]bool{}
			var labels []string
			for _, i := range in.Answers {
				if i < 1 || i > len(q.Choices) || seen[i] {
					return invalid
				}
				seen[i] = true
				labels = append(labels, q.Choices[i-1])
			}
			value = strings.Join(labels, ", ")
		}
		if value == "" || len([]rune(value)) > 500 || strings.ContainsRune(value, 0) {
			return invalid
		}
	}
	if e = tx.InsertDailyAnswer(ctx, m.ID, m.Me, m.Day, value); e != nil {
		return e
	}
	if value == "" {
		return nil
	}
	answers, e := tx.DailyAnswers(ctx, m.ID, m.Day, m.Me, fmt.Sprint("task:", m.Day))
	if e != nil || answers.Peer == nil || *answers.Peer == "" {
		return e
	}
	return award(ctx, tx, m.ID, fmt.Sprint("task:", m.Day), o.values["daily_challenge_xp"])
}
