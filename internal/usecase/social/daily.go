package social

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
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

// Lock the pair before creating the first snapshot, including concurrent GETs.
func (m match) dayView(ctx context.Context, tx pgx.Tx) (object, error) {
	if _, e := tx.Exec(ctx, "SELECT id FROM weekly_match WHERE id=$1 FOR UPDATE", m.ID); e != nil {
		return nil, e
	}
	g, e := m.game(ctx, tx, m.Day)
	if e != nil {
		return nil, e
	}
	if g.Stage == "start" {
		pool := topics[m.Day-1]
		p := strings.Split(pool[rand.IntN(len(pool))], "|")
		if p[0] == "scale" {
			p = append(p, "1", "2", "3", "4", "5")
		}
		if _, e = tx.Exec(ctx, "INSERT INTO weekly_question VALUES($1,$2,1,$3,$4)", m.ID, m.Day, p[1], p[0]); e != nil {
			return nil, e
		}
		if _, e = tx.Exec(ctx, "INSERT INTO weekly_option SELECT $1,$2,1,i,v FROM unnest($3::text[]) WITH ORDINALITY t(v,i)", m.ID, m.Day, p[2:]); e != nil {
			return nil, e
		}
		g, e = m.game(ctx, tx, m.Day)
		if e != nil {
			return nil, e
		}
	}
	q := g.Questions[0]
	q.Reveal = nil
	out := object{"question": q, "stage": "self"}
	var mine, peer *string
	var xp int
	e = tx.QueryRow(ctx, `SELECT max(coalesce(response,o.label,'')) FILTER(WHERE profile_id=$3),
 max(coalesce(response,o.label,'')) FILTER(WHERE profile_id<>$3),
 coalesce((SELECT amount FROM weekly_match_xp WHERE match_id=$1 AND event_key=$4),0)
 FROM weekly_answer a LEFT JOIN weekly_option o USING(match_id,round_no,position,choice)
 WHERE match_id=$1 AND round_no=$2 AND NOT guess`, m.ID, m.Day, m.Me, fmt.Sprint("task:", m.Day)).Scan(&mine, &peer, &xp)
	if e != nil {
		return nil, e
	}
	switch {
	case mine != nil && *mine == "" || peer != nil && *peer == "":
		out["stage"] = "skipped"
	case mine != nil && peer != nil:
		out["stage"] = "results"
		out["mine"] = *mine
		out["peer"] = *peer
		out["xp"] = xp
	case mine != nil:
		out["stage"] = "waiting"
	}
	return out, nil
}

func (m match) answerDay(ctx context.Context, tx pgx.Tx, o *options, in input) error {
	if in.Guess || in.Action != "answer" && in.Action != "skip" {
		return invalid
	}
	view, e := m.dayView(ctx, tx)
	if e != nil {
		return e
	}
	if view["stage"] != "self" {
		return stale
	}
	q := view["question"].(question)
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
	if _, e = tx.Exec(ctx, "INSERT INTO weekly_answer(match_id,profile_id,round_no,position,guess,response) VALUES($1,$2,$3,1,false,nullif($4,''))", m.ID, m.Me, m.Day, value); e != nil {
		return e
	}
	view, e = m.dayView(ctx, tx)
	if e != nil || view["stage"] != "results" {
		return e
	}
	return award(ctx, tx, m.ID, fmt.Sprint("task:", m.Day), o.values["daily_challenge_xp"])
}
