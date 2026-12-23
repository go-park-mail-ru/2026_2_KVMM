package domain

import "time"

// Comment — текстовый комментарий к публикации.
//
//easyjson:json
type Comment struct {
	Attachments []Attachment `json:"attachments,omitempty"`
	ID          int64        `json:"-"`
	AuthorID    int64        `json:"-"`
	Text        string       `json:"text"`
	Author      ShortProfile `json:"author"`
	CreatedAt   time.Time    `json:"created_at"`
}

//easyjson:json
type CommentsResponse struct {
	Comments   []Comment `json:"comments"`
	HasMore    bool      `json:"has_more"`
	NextCursor string    `json:"next_cursor,omitempty"`
}

//easyjson:json
type CreateCommentRequest struct {
	AttachmentUIDs []string `json:"attachment_uids,omitempty"`
	Text           string   `json:"text"`
}
