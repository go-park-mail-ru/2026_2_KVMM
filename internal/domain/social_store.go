package domain

import (
	"context"
	"time"
)

// SocialMatch описывает состояние пары, загруженное в транзакции.
type SocialMatch struct {
	ID, Status                   string
	Me, Peer                     int64
	Accepted, BothGames, Friends bool
	Continue                     *bool
	Expires                      time.Time
	Start, End, Final            *time.Time
	Chat                         string
	Day, Days                    int
}

type SocialCandidate struct {
	ID               int64
	Mode, Goal, Pace string
	Wait             float64
	Recent           bool
	Interests        []string
}

type SocialQuestionRow struct {
	Prompt, Format string
	Choices        []string
	Answers        []int
}
type SocialQuestionInsert struct {
	Prompt  string
	Choices []string
}
type SocialSettingUpdate struct {
	Name  string
	Value any
}

type SocialGameProgress struct {
	Self, Guess     int
	Mine, Predicted bool
}
type SocialDailyAnswers struct {
	Mine, Peer *string
	XP         int
}
type SocialMatchView struct {
	Peer          map[string]any
	Days          []int
	XP, Tasks     int
	Mine, Blocked bool
}

type SocialRepository interface {
	Begin(context.Context) (SocialTransaction, error)
}

// SocialTransaction объединяет операции, которые должны использовать одну транзакцию.
// Сценарий определяет последовательность вызовов и завершает транзакцию явно.
type SocialTransaction interface {
	Commit(context.Context) error
	Rollback(context.Context) error
	LockMatch(context.Context, string) error
	GameQuestions(context.Context, string, int, int64) ([]SocialQuestionRow, error)
	GameProgress(context.Context, string, int, int64) (SocialGameProgress, error)
	UsedQuestions(context.Context, string) ([]string, error)
	InsertQuestions(context.Context, string, int, []SocialQuestionInsert) error
	InsertDailyQuestion(context.Context, string, int, string, string, []string) error
	DailyAnswers(context.Context, string, int, int64, string) (SocialDailyAnswers, error)
	InsertDailyAnswer(context.Context, string, int64, int, string) error
	InsertGameAnswer(context.Context, string, int64, int, int, bool, int) error
	Match(context.Context, string, int64, bool) (SocialMatch, error)
	CloseMatch(context.Context, string, string) error
	ReleaseMatch(context.Context, string) error
	ScheduleRematch(context.Context, int64, int64, int) error
	IsUnblocked(context.Context, int64, int64) (bool, error)
	SetFinal(context.Context, string) error
	AcceptMatch(context.Context, string, int64) error
	BothAccepted(context.Context, string) (bool, error)
	WeeklyChat(context.Context, int64, int64) (int64, error)
	ActivateMatch(context.Context, string, int64, int, int) error
	SchedulePair(context.Context, int64, int64) error
	ScheduleOffer(context.Context, int64, int64) error
	SetContinuation(context.Context, string, int64, bool) error
	BothContinue(context.Context, string) (bool, error)
	WeeklyFriends(context.Context, int64, int64) error
	Unblock(context.Context, int64, string) error
	ReservedPair(context.Context, int64, int64) (string, bool, error)
	Award(context.Context, string, string, int) error
	AdultMessage(context.Context, int64) (string, bool, error)
	TrySchedulerLock(context.Context) (bool, error)
	ExpiredMatches(context.Context) ([]string, error)
	ClearSkipped(context.Context) error
	Candidates(context.Context, int) ([]SocialCandidate, error)
	RotateCandidates(context.Context, []int64) error
	AllowedCandidates(context.Context, int64, []int64, int) ([]int64, error)
	CreateOffer(context.Context, int, []int64) error
	PendingMatch(context.Context, int64) (string, bool, error)
	RequestMatch(context.Context, int64, int) (bool, error)
	MarkActive(context.Context, int64) error
	MatchHistory(context.Context, int64) ([]map[string]any, error)
	ReservedMatch(context.Context, int64) (string, error)
	MatchView(context.Context, int64, int64, string, int, bool) (SocialMatchView, error)
	EnsureSettings(context.Context, int64) error
	ReadSettings(context.Context, int64) (map[string]any, error)
	UpdateSettings(context.Context, int64, string, []SocialSettingUpdate, bool) error
	ProfileID(context.Context, string) (int64, error)
	LockScheduler(context.Context) error
	LockPair(context.Context, string) error
	BlockProfile(context.Context, int64, int64) error
	CancelRelationship(context.Context, int64, int64) error
}
