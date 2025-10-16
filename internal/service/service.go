package service

import (
	"github.com/rs/zerolog"
	"github.com/wb-go/wbf/ginext"
	"net/http"
	"strconv"
	"strings"
	"time"

	"thirdOne/internal/dto"
	"thirdOne/internal/model"
	"thirdOne/internal/repo"
	"thirdOne/pkg/validator"
)

type Service interface {
	CreateComment(ctx *ginext.Context)
	GetComments(ctx *ginext.Context)
	DeleteComments(ctx *ginext.Context)
	SearchComments(ctx *ginext.Context)
}

type service struct {
	repo repo.Repository
	log  *zerolog.Logger
}

func NewService(repo repo.Repository, logger *zerolog.Logger) Service {
	return &service{
		repo: repo,
		log:  logger,
	}
}

func (s *service) CreateComment(ctx *ginext.Context) {
	var req dto.CreateCommentRequest

	if err := ctx.ShouldBindJSON(&req); err != nil {
		s.log.Error().Err(err).Msg("invalid request format")
		dto.BadResponseError(ctx, dto.FieldBadFormat, "Invalid JSON payload")
		return
	}

	if err := validator.Validate(ctx, req); err != nil {
		s.log.Error().Err(err).Msg("validation failed")
		dto.BadResponseError(ctx, dto.FieldIncorrect, err.Error())
		return
	}

	comment := model.Comment{
		ParentID:  req.ParentID,
		Author:    req.Author,
		Content:   req.Content,
		CreatedAt: time.Now(),
	}

	id, err := s.repo.CreateComment(ctx.Request.Context(), comment)
	if err != nil {
		if strings.Contains(err.Error(), "parent comment not found") {
			s.log.Warn().Err(err).Msg("invalid parent_id")
			dto.BadResponseError(ctx, dto.FieldIncorrect, "Parent comment does not exist")
			return
		}
		s.log.Error().Err(err).Msg("failed to create comment")
		dto.InternalServerError(ctx)
		return
	}

	comment.ID = id

	resp := dto.CommentResponse{
		ID:        comment.ID,
		ParentID:  comment.ParentID,
		Author:    comment.Author,
		Content:   comment.Content,
		CreatedAt: comment.CreatedAt,
		Replies:   []*dto.CommentResponse{},
	}

	ctx.JSON(http.StatusCreated, dto.Response{
		Status: "ok",
		Data:   resp,
	})
}

func (s *service) GetComments(ctx *ginext.Context) {
	idStr := ctx.Param("id")
	rootID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		s.log.Error().Err(err).Msg("invalid comment id")
		dto.BadResponseError(ctx, dto.FieldIncorrect, "Invalid comment id")
		return
	}

	limitStr := ctx.Query("limit")
	offsetStr := ctx.Query("offset")
	limit := 10
	offset := 0
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
		limit = l
	}
	if o, err := strconv.Atoi(offsetStr); err == nil && o >= 0 {
		offset = o
	}

	comments, err := s.repo.GetCommentTree(ctx.Request.Context(), rootID, limit, offset)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			s.log.Warn().Err(err).Msg("comment not found")
			dto.BadResponseError(ctx, dto.FieldIncorrect, "Comment not found")
			return
		}
		s.log.Error().Err(err).Msg("failed to get comments")
		dto.InternalServerError(ctx)
		return
	}

	if len(comments) == 0 {
		s.log.Warn().Msg("comment not found")
		dto.BadResponseError(ctx, dto.FieldIncorrect, "Comment not found")
		return
	}

	resp := buildCommentTree(comments, rootID, limit, offset)
	dto.SuccessResponse(ctx, resp)
}

func buildCommentTree(comments []model.Comment, rootID int64, limit, offset int) []dto.CommentResponse {
	idMap := make(map[int64]*dto.CommentResponse)
	for _, c := range comments {
		idMap[c.ID] = &dto.CommentResponse{
			ID:        c.ID,
			ParentID:  c.ParentID,
			Author:    c.Author,
			Content:   c.Content,
			CreatedAt: c.CreatedAt,
			Replies:   []*dto.CommentResponse{},
		}
	}

	for _, node := range idMap {
		if node.ParentID != nil {
			if parent, ok := idMap[*node.ParentID]; ok {
				parent.Replies = append(parent.Replies, node)
			}
		}
	}

	root, ok := idMap[rootID]
	if !ok {
		return []dto.CommentResponse{}
	}

	children := root.Replies
	start := offset
	if start > len(children) {
		start = len(children)
	}
	end := start + limit
	if end > len(children) {
		end = len(children)
	}
	root.Replies = children[start:end]

	return []dto.CommentResponse{*root}
}

func (s *service) DeleteComments(ctx *ginext.Context) {
	idStr := ctx.Param("id")
	commentID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		s.log.Error().Err(err).Msg("invalid comment id")
		dto.BadResponseError(ctx, dto.FieldIncorrect, "Invalid comment id")
		return
	}

	err = s.repo.DeleteComment(ctx.Request.Context(), commentID)
	if err != nil {
		if strings.Contains(err.Error(), "comment not found") {
			s.log.Warn().Err(err).Msg("comment not found")
			dto.BadResponseError(ctx, dto.FieldIncorrect, "Comment not found")
			return
		}
		s.log.Error().Err(err).Msg("failed to delete comment")
		dto.InternalServerError(ctx)
		return
	}

	dto.SuccessResponse(ctx, map[string]string{"message": "Comment deleted successfully"})
}

func (s *service) SearchComments(ctx *ginext.Context) {
	query := ctx.Query("q")
	if query == "" {
		dto.BadResponseError(ctx, dto.FieldIncorrect, "Search query cannot be empty")
		return
	}

	limitStr := ctx.Query("limit")
	offsetStr := ctx.Query("offset")
	limit := 10
	offset := 0
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
		limit = l
	}
	if o, err := strconv.Atoi(offsetStr); err == nil && o >= 0 {
		offset = o
	}

	comments, err := s.repo.SearchComments(ctx.Request.Context(), query, limit, offset)
	if err != nil {
		s.log.Error().Err(err).Msg("failed to search comments")
		dto.InternalServerError(ctx)
		return
	}

	res := make([]dto.CommentResponse, len(comments))
	for i, c := range comments {
		res[i] = dto.CommentResponse{
			ID:        c.ID,
			ParentID:  c.ParentID,
			Author:    c.Author,
			Content:   c.Content,
			CreatedAt: c.CreatedAt,
			Replies:   []*dto.CommentResponse{},
		}
	}

	dto.SuccessResponse(ctx, res)
}
