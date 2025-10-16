package dto

import (
	"github.com/wb-go/wbf/ginext"
	"time"
)

const (
	FieldBadFormat     = "FIELD_BADFORMAT"
	FieldIncorrect     = "FIELD_INCORRECT"
	ServiceUnavailable = "SERVICE_UNAVAILABLE"
	InternalError      = "Service is currently unavailable. Please try again later."

	CommentNotFound      = "COMMENT_NOT_FOUND"
	ParentNotFound       = "PARENT_NOT_FOUND"
	CommentAlreadyExists = "COMMENT_ALREADY_EXISTS"
)

type CreateCommentRequest struct {
	ParentID *int64 `json:"parentId,omitempty"` // теперь int64
	Content  string `json:"content" validate:"required,min=1,max=2000"`
	Author   string `json:"author" validate:"required,min=1,max=100"`
}

type SearchRequest struct {
	Query    string `json:"query" validate:"required,min=1"`
	Page     int    `json:"page,omitempty" validate:"omitempty,min=1"`
	PageSize int    `json:"pageSize,omitempty" validate:"omitempty,min=1,max=100"`
	Sort     string `json:"sort,omitempty" validate:"omitempty,oneof=asc desc"`
}

type CommentResponse struct {
	ID        int64              `json:"id"`
	ParentID  *int64             `json:"parentId,omitempty"`
	Author    string             `json:"author"`
	Content   string             `json:"content"`
	CreatedAt time.Time          `json:"createdAt"`
	Replies   []*CommentResponse `json:"replies"`
}

type PagedCommentsResponse struct {
	Comments []CommentResponse `json:"comments"`
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
	Total    int               `json:"total"`
}

type SearchResponse struct {
	Results  []CommentResponse `json:"results"`
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
	Total    int               `json:"total"`
}

type Response struct {
	Status string      `json:"status"`
	Error  *Error      `json:"error,omitempty"`
	Data   interface{} `json:"data,omitempty"`
}

type Error struct {
	Code string `json:"code"`
	Desc string `json:"desc"`
}

func BadResponseError(c *ginext.Context, code, desc string) {
	c.JSON(400, Response{
		Status: "error",
		Error: &Error{
			Code: code,
			Desc: desc,
		},
	})
}

func InternalServerError(c *ginext.Context) {
	c.JSON(500, Response{
		Status: "error",
		Error: &Error{
			Code: ServiceUnavailable,
			Desc: InternalError,
		},
	})
}

func FieldBadFormatError(c *ginext.Context, fieldName string) {
	BadResponseError(c, FieldBadFormat, "Field '"+fieldName+"' has bad format")
}

func FieldIncorrectError(c *ginext.Context, fieldName string) {
	BadResponseError(c, FieldIncorrect, "Field '"+fieldName+"' is incorrect")
}

func CommentNotFoundError(c *ginext.Context) {
	BadResponseError(c, CommentNotFound, "Comment not found")
}

func ParentNotFoundError(c *ginext.Context) {
	BadResponseError(c, ParentNotFound, "Parent comment not found")
}

func SuccessResponse(c *ginext.Context, data interface{}) {
	c.JSON(200, Response{
		Status: "ok",
		Data:   data,
	})
}

func SuccessCreatedResponse(c *ginext.Context, data interface{}) {
	c.JSON(201, Response{
		Status: "ok",
		Data:   data,
	})
}
