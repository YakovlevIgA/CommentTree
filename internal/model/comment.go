package model

import "time"

type Comment struct {
	ID        int64     `db:"id"`
	ParentID  *int64    `db:"parent_id"`
	Author    string    `db:"author"`
	Content   string    `db:"content"`
	Path      string    `db:"path"`
	CreatedAt time.Time `db:"created_at"`
}

type CommentWithReplies struct {
	Comment
	Replies []CommentWithReplies `db:"-"`
}
