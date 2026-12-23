package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func messageRows(ids ...int64) *pgxmock.Rows {
	rows := pgxmock.NewRows([]string{
		"id", "uid", "chat_id", "author_id", "message_text", "repost_from", "reply_from",
		"created_at", "updated_at", "deleted_at", "author_uid", "repost_from_uid", "reply_from_uid", "saved_post",
	})
	for _, id := range ids {
		var repost any
		var reply any
		var repostUID any
		var replyUID any
		if id == 12 {
			repost = int64(10)
			reply = int64(11)
			repostUID = pgtype.UUID{Bytes: [16]byte{10}, Valid: true}
			replyUID = pgtype.UUID{Bytes: [16]byte{11}, Valid: true}
		}
		rows.AddRow(
			id,
			pgtype.UUID{Bytes: [16]byte{byte(id)}, Valid: true},
			1,
			2,
			"message",
			repost,
			reply,
			time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
			nil,
			nil,
			pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
			repostUID,
			replyUID, nil,
		)
	}
	return rows
}

func TestMessageRepositoryCreateAndList(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewMessageRepository(mock)

	text := "hello"
	repost := int64(10)
	reply := int64(11)
	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(requireParticipantQuery)).
		WithArgs(int64(1), int64(2)).
		WillReturnRows(pgxmock.NewRows([]string{"profile_id"}).AddRow(2))
	mock.ExpectQuery(queryPattern(checkRepostAccessQuery)).
		WithArgs(repost, int64(2)).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(repost))
	mock.ExpectQuery(queryPattern(checkReplyChatQuery)).
		WithArgs(reply, int64(1)).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(reply))
	mock.ExpectQuery(queryPattern(createMessageQuery)).
		WithArgs(int64(1), int64(2), text, repost, reply).
		WillReturnRows(messageRows(12))
	mock.ExpectCommit()
	message, err := repository.Create(ctx, CreateMessageParams{
		ChatID: 1, AuthorID: 2, MessageText: &text, RepostFrom: &repost, ReplyFrom: &reply,
	})
	if err != nil || message.ID != 12 || message.RepostFrom == nil || *message.RepostFrom != 10 {
		t.Fatalf("Create() = %+v, %v", message, err)
	}
	if message.AuthorUID != "02000000-0000-0000-0000-000000000000" {
		t.Fatalf("Create() author_uid = %q", message.AuthorUID)
	}
	if _, err := repository.ListMessages(ctx, 0, 0, 10); !errors.Is(err, ErrChatNotFound) {
		t.Fatalf("ListMessages(invalid) error = %v", err)
	}
	mock.ExpectQuery(queryPattern(listMessagesQuery)).
		WithArgs(int64(1), int64(0), 3).
		WillReturnRows(messageRows(12, 11, 10))
	mock.ExpectQuery(queryPattern(parentMessagesQuery)).
		WithArgs(pgxmock.AnyArg()).
		WillReturnRows(messageRows(10, 11))
	response, err := repository.ListMessages(ctx, 1, -1, 2)
	if err != nil || len(response.Messages) != 2 || !response.HasMore || response.NextCursor != 11 || len(response.Parents) != 2 {
		t.Fatalf("ListMessages() = %+v, %v", response, err)
	}
	if got := response.Messages[0].AuthorUID; got != message.AuthorUID {
		t.Fatalf("ListMessages() author_uid = %q", got)
	}
	if got := response.Messages[0].ReplyFromUID; got == nil || *got != "0b000000-0000-0000-0000-000000000000" {
		t.Fatalf("ListMessages() reply_from = %v", got)
	}
	if got := response.Messages[0].RepostFromUID; got == nil || *got != "0a000000-0000-0000-0000-000000000000" {
		t.Fatalf("ListMessages() repost_from = %v", got)
	}

	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(requireParticipantQuery)).
		WithArgs(int64(1), int64(2)).
		WillReturnRows(pgxmock.NewRows([]string{"profile_id"}).AddRow(2))
	mock.ExpectQuery(queryPattern(createMessageQuery)).
		WithArgs(int64(1), int64(2), nil, nil, nil).
		WillReturnError(pgx.ErrNoRows)
	mock.ExpectRollback()
	if _, err := repository.Create(ctx, CreateMessageParams{ChatID: 1, AuthorID: 2}); !errors.Is(err, ErrMessageNotFound) {
		t.Fatalf("Create(missing) error = %v", err)
	}
}

func TestMessageHelpers(t *testing.T) {
	messages := []domain.Message{
		{RepostFrom: int64PointerValue(10), ReplyFrom: int64PointerValue(11)},
		{RepostFrom: int64PointerValue(10)},
		{},
	}
	ids := collectParentIDs(messages)
	if len(ids) != 2 || ids[0] != 10 || ids[1] != 11 {
		t.Fatalf("collectParentIDs() = %v", ids)
	}
	page, next, more := paginateMessages([]domain.Message{{ID: 1}, {ID: 2}, {ID: 3}}, 2)
	if len(page) != 2 || next != 2 || !more {
		t.Fatal("message pagination is incorrect")
	}
	page, next, more = paginateMessages(nil, 2)
	if len(page) != 0 || next != 0 || more {
		t.Fatal("empty message pagination is incorrect")
	}
}

func int64PointerValue(value int64) *int64 { return &value }
