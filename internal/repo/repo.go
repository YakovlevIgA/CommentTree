package repo

import (
	"context"
	"fmt"
	"github.com/lib/pq"
	"github.com/rs/zerolog"
	"github.com/wb-go/wbf/dbpg"
	"io/ioutil"
	"path/filepath"
	"thirdOne/internal/model"
)

type Repository interface {
	CreateComment(ctx context.Context, c model.Comment) (int64, error)
	GetCommentTree(ctx context.Context, id int64, limit, offset int) ([]model.Comment, error)
	DeleteComment(ctx context.Context, id int64) error
	MigrateUp(migrationsDir string) error
	MigrateDown(migrationsDir string) error
	SearchComments(ctx context.Context, query string, limit, offset int) ([]model.Comment, error)
}

type repository struct {
	db  *dbpg.DB
	log *zerolog.Logger
	ctx context.Context
}

func NewRepository(ctx context.Context, db *dbpg.DB, log *zerolog.Logger) (Repository, error) {
	if db == nil {
		return nil, fmt.Errorf("db cannot be nil")
	}
	if _, err := db.Master.QueryContext(ctx, "SELECT 1"); err != nil {
		return nil, fmt.Errorf("failed to connect to DB: %w", err)
	}

	return &repository{
		db:  db,
		log: log,
		ctx: ctx,
	}, nil
}

func (r *repository) MigrateUp(migrationsDir string) error {
	files, err := filepath.Glob(filepath.Join(migrationsDir, "*.up.sql"))
	if err != nil {
		return fmt.Errorf("failed to read migration files: %w", err)
	}

	for _, file := range files {
		sqlBytes, err := ioutil.ReadFile(file)
		if err != nil {
			return fmt.Errorf("failed to read migration file %s: %w", file, err)
		}

		if _, err := r.db.Master.ExecContext(r.ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("failed to apply migration %s: %w", file, err)
		}
	}

	r.log.Info().Msgf("Migrations applied successfully from %s", migrationsDir)
	return nil
}

func (r *repository) MigrateDown(migrationsDir string) error {
	files, err := filepath.Glob(filepath.Join(migrationsDir, "*.down.sql"))
	if err != nil {
		return fmt.Errorf("failed to read rollback files: %w", err)
	}

	for _, file := range files {
		sqlBytes, err := ioutil.ReadFile(file)
		if err != nil {
			return fmt.Errorf("failed to read rollback file %s: %w", file, err)
		}

		if _, err := r.db.Master.ExecContext(r.ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("failed to rollback migration %s: %w", file, err)
		}
	}

	r.log.Info().Msgf("Migrations rolled back successfully from %s", migrationsDir)
	return nil
}

func (r *repository) CreateComment(ctx context.Context, c model.Comment) (int64, error) {
	tx, err := r.db.Master.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to start transaction: %w", err)
	}
	defer tx.Rollback()

	if c.ParentID != nil {
		rows, err := tx.QueryContext(ctx, "SELECT 1 FROM comments WHERE id = $1", *c.ParentID)
		if err != nil {
			return 0, fmt.Errorf("failed to check parent: %w", err)
		}
		exists := rows.Next()
		rows.Close()
		if !exists {
			return 0, fmt.Errorf("parent comment not found")
		}
	}

	rows, err := tx.QueryContext(ctx, `
        INSERT INTO comments (parent_id, author, content, created_at)
        VALUES ($1, $2, $3, $4)
        RETURNING id
    `, c.ParentID, c.Author, c.Content, c.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("failed to insert comment: %w", err)
	}
	var id int64
	if rows.Next() {
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, fmt.Errorf("failed to scan inserted id: %w", err)
		}
	} else {
		rows.Close()
		return 0, fmt.Errorf("failed to get inserted id")
	}
	rows.Close()

	path := fmt.Sprintf("%d", id)
	if c.ParentID != nil {
		rows, err := tx.QueryContext(ctx, "SELECT path::text FROM comments WHERE id = $1", *c.ParentID)
		if err != nil {
			return 0, fmt.Errorf("failed to get parent path: %w", err)
		}
		var parentPath string
		if rows.Next() {
			if err := rows.Scan(&parentPath); err != nil {
				rows.Close()
				return 0, fmt.Errorf("failed to scan parent path: %w", err)
			}
		}
		rows.Close()
		path = fmt.Sprintf("%s.%d", parentPath, id)
	}

	_, err = tx.ExecContext(ctx, "UPDATE comments SET path=$1::ltree WHERE id=$2", path, id)
	if err != nil {
		return 0, fmt.Errorf("failed to update path: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return id, nil
}

func (r *repository) DeleteComment(ctx context.Context, id int64) error {
	tx, err := r.db.Master.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to start transaction: %w", err)
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, "SELECT path::text FROM comments WHERE id=$1", id)
	if err != nil {
		return fmt.Errorf("failed to query comment path: %w", err)
	}
	var targetPath string
	if rows.Next() {
		if err := rows.Scan(&targetPath); err != nil {
			rows.Close()
			return fmt.Errorf("failed to scan comment path: %w", err)
		}
	} else {
		rows.Close()
		return fmt.Errorf("comment not found")
	}
	rows.Close()

	_, err = tx.ExecContext(ctx, "DELETE FROM comments WHERE path <@ $1::ltree", targetPath)
	if err != nil {
		return fmt.Errorf("failed to delete comments: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (r *repository) GetCommentTree(ctx context.Context, id int64, limit, offset int) ([]model.Comment, error) {
	rows, err := r.db.QueryContext(ctx, `
        SELECT path::text
        FROM comments
        WHERE id = $1
    `, id)
	if err != nil {
		return nil, fmt.Errorf("failed to query root path: %w", err)
	}
	defer rows.Close()

	var rootPath string
	if rows.Next() {
		if err := rows.Scan(&rootPath); err != nil {
			return nil, fmt.Errorf("failed to scan root path: %w", err)
		}
	} else {
		return nil, fmt.Errorf("comment not found")
	}

	rowsChildren, err := r.db.QueryContext(ctx, `
        SELECT id
        FROM comments
        WHERE parent_id = $1
        ORDER BY created_at
        LIMIT $2 OFFSET $3
    `, id, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to query children: %w", err)
	}
	defer rowsChildren.Close()

	var childIDs []int64
	for rowsChildren.Next() {
		var childID int64
		if err := rowsChildren.Scan(&childID); err != nil {
			return nil, fmt.Errorf("failed to scan child id: %w", err)
		}
		childIDs = append(childIDs, childID)
	}

	if len(childIDs) == 0 {
		rowsRoot, err := r.db.QueryContext(ctx, `
            SELECT id, parent_id, author, content, path::text, created_at
            FROM comments
            WHERE id = $1
        `, id)
		if err != nil {
			return nil, fmt.Errorf("failed to query root comment: %w", err)
		}
		defer rowsRoot.Close()

		var rootComment model.Comment
		if rowsRoot.Next() {
			if err := rowsRoot.Scan(&rootComment.ID, &rootComment.ParentID, &rootComment.Author, &rootComment.Content, &rootComment.Path, &rootComment.CreatedAt); err != nil {
				return nil, fmt.Errorf("failed to scan root comment: %w", err)
			}
		}
		return []model.Comment{rootComment}, nil
	}

	query := `
        SELECT id, parent_id, author, content, path::text, created_at
        FROM comments
        WHERE path <@ ANY($1::ltree[])
           OR id = $2
        ORDER BY path
    `
	var ltreePaths []string
	for _, childID := range childIDs {
		rowsP, err := r.db.QueryContext(ctx, "SELECT path::text FROM comments WHERE id=$1", childID)
		if err != nil {
			return nil, fmt.Errorf("failed to query child path: %w", err)
		}
		if rowsP.Next() {
			var p string
			if err := rowsP.Scan(&p); err != nil {
				rowsP.Close()
				return nil, fmt.Errorf("failed to scan child path: %w", err)
			}
			ltreePaths = append(ltreePaths, p)
		}
		rowsP.Close()
	}

	rowsTree, err := r.db.QueryContext(ctx, query, pq.Array(ltreePaths), id)
	if err != nil {
		return nil, fmt.Errorf("failed to query comment tree: %w", err)
	}
	defer rowsTree.Close()

	var comments []model.Comment
	for rowsTree.Next() {
		var c model.Comment
		if err := rowsTree.Scan(&c.ID, &c.ParentID, &c.Author, &c.Content, &c.Path, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan comment row: %w", err)
		}
		comments = append(comments, c)
	}

	return comments, nil
}

func (r *repository) SearchComments(ctx context.Context, query string, limit, offset int) ([]model.Comment, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, parent_id, author, content, path::text, created_at
		FROM comments
		WHERE to_tsvector('russian', content) @@ plainto_tsquery('russian', $1)
		ORDER BY created_at
		LIMIT $2 OFFSET $3
	`, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to search comments: %w", err)
	}
	defer rows.Close()

	var comments []model.Comment
	for rows.Next() {
		var c model.Comment
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Author, &c.Content, &c.Path, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan comment: %w", err)
		}
		comments = append(comments, c)
	}
	return comments, nil
}
