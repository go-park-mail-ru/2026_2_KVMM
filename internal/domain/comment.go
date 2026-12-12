package domain

import "time"

// Comment — текстовый комментарий к публикации.
type Comment struct {
	ID        int64        `json:"-"`
	AuthorID  int64        `json:"-"`
	Text      string       `json:"text"`
	Author    ShortProfile `json:"author"`
	CreatedAt time.Time    `json:"created_at"`
}

type CommentsResponse struct {
	Comments   []Comment `json:"comments"`
	HasMore    bool      `json:"has_more"`
	NextCursor string    `json:"next_cursor,omitempty"`
}

type CreateCommentRequest struct {
	Text string `json:"text"`
}
