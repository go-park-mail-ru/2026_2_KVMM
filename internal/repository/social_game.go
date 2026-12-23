package repository

import (
	"context"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
)

func (t *socialTransaction) GameQuestions(ctx context.Context, id string, round int, user int64) ([]domain.SocialQuestionRow, error) {
	rows, err := t.tx.Query(ctx, socialGameQuestionsQuery, id, round, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.SocialQuestionRow
	for rows.Next() {
		var q domain.SocialQuestionRow
		if err = rows.Scan(&q.Prompt, &q.Format, &q.Choices, &q.Answers); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}
func (t *socialTransaction) GameProgress(ctx context.Context, id string, round int, user int64) (domain.SocialGameProgress, error) {
	var p domain.SocialGameProgress
	err := t.tx.QueryRow(ctx, socialGameProgressQuery, id, round, user).Scan(&p.Self, &p.Guess, &p.Mine, &p.Predicted)
	return p, normalizeSocialError(err)
}
func (t *socialTransaction) UsedQuestions(ctx context.Context, id string) ([]string, error) {
	rows, err := t.tx.Query(ctx, socialUsedQuestionsQuery, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
func (t *socialTransaction) InsertQuestions(ctx context.Context, id string, round int, questions []domain.SocialQuestionInsert) error {
	batch := &pgx.Batch{}
	for i, q := range questions {
		batch.Queue(socialInsertGameQuestionQuery, id, round, i+1, q.Prompt)
		batch.Queue(socialInsertGameOptionsQuery, id, round, i+1, q.Choices)
	}
	return t.tx.SendBatch(ctx, batch).Close()
}
func (t *socialTransaction) InsertDailyQuestion(ctx context.Context, id string, day int, prompt, format string, choices []string) error {
	if _, err := t.tx.Exec(ctx, socialInsertDailyQuestionQuery, id, day, prompt, format); err != nil {
		return err
	}
	_, err := t.tx.Exec(ctx, socialInsertDailyOptionsQuery, id, day, choices)
	return err
}
func (t *socialTransaction) DailyAnswers(ctx context.Context, id string, day int, user int64, key string) (domain.SocialDailyAnswers, error) {
	var a domain.SocialDailyAnswers
	err := t.tx.QueryRow(ctx, socialDailyAnswersQuery, id, day, user, key).Scan(&a.Mine, &a.Peer, &a.XP)
	return a, normalizeSocialError(err)
}
func (t *socialTransaction) InsertDailyAnswer(ctx context.Context, id string, user int64, day int, value string) error {
	_, err := t.tx.Exec(ctx, socialInsertDailyAnswerQuery, id, user, day, value)
	return err
}
func (t *socialTransaction) InsertGameAnswer(ctx context.Context, id string, user int64, round, pos int, guess bool, n int) error {
	_, err := t.tx.Exec(ctx, socialInsertGameAnswerQuery, id, user, round, pos, guess, n)
	return err
}

const (
	socialGameQuestionsQuery = `SELECT prompt,format,ARRAY(SELECT label FROM weekly_option o WHERE (o.match_id,o.round_no,o.position)=(q.match_id,q.round_no,q.position) ORDER BY choice),
 ARRAY(SELECT coalesce(choice,0)::int FROM weekly_answer a WHERE (a.match_id,a.round_no,a.position)=(q.match_id,q.round_no,q.position)
 ORDER BY guess,profile_id<>$3)
 FROM weekly_question q WHERE match_id=$1 AND round_no=$2 ORDER BY position`
	socialGameProgressQuery = `SELECT count(DISTINCT profile_id) FILTER(WHERE NOT guess),count(DISTINCT profile_id) FILTER(WHERE guess),
 count(*) FILTER(WHERE profile_id=$3 AND NOT guess)>0,count(*) FILTER(WHERE profile_id=$3 AND guess)>0
 FROM weekly_answer WHERE match_id=$1 AND round_no=$2`
	socialUsedQuestionsQuery       = "SELECT prompt FROM weekly_question WHERE match_id=$1"
	socialInsertGameQuestionQuery  = "INSERT INTO weekly_question VALUES($1,$2,$3,$4)"
	socialInsertGameOptionsQuery   = "INSERT INTO weekly_option SELECT $1,$2,$3,i,label FROM unnest($4::text[]) WITH ORDINALITY AS t(label,i)"
	socialInsertDailyQuestionQuery = "INSERT INTO weekly_question VALUES($1,$2,1,$3,$4)"
	socialInsertDailyOptionsQuery  = "INSERT INTO weekly_option SELECT $1,$2,1,i,v FROM unnest($3::text[]) WITH ORDINALITY t(v,i)"
	socialDailyAnswersQuery        = `SELECT max(coalesce(response,o.label,'')) FILTER(WHERE profile_id=$3),
 max(coalesce(response,o.label,'')) FILTER(WHERE profile_id<>$3),
 coalesce((SELECT amount FROM weekly_match_xp WHERE match_id=$1 AND event_key=$4),0)
 FROM weekly_answer a LEFT JOIN weekly_option o USING(match_id,round_no,position,choice)
 WHERE match_id=$1 AND round_no=$2 AND NOT guess`
	socialInsertDailyAnswerQuery = "INSERT INTO weekly_answer(match_id,profile_id,round_no,position,guess,response) VALUES($1,$2,$3,1,false,nullif($4,''))"
	socialInsertGameAnswerQuery  = `INSERT INTO weekly_answer VALUES($1,$2,$3,$4,$5,NULLIF($6::smallint,0))`
)
