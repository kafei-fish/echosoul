package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/domain/repository"
	pkgerrors "github.com/LiXiaolong/echosoul/pkg/errors"
)

// compile-time interface check
var _ repository.DocumentRepository = (*DocumentRepoSQLite)(nil)

// DocumentRepoSQLite implements repository.DocumentRepository with SQLite.
type DocumentRepoSQLite struct {
	db *sql.DB
}

// NewDocumentRepo creates a DocumentRepoSQLite backed by the given sql.DB.
func NewDocumentRepo(db *sql.DB) *DocumentRepoSQLite {
	return &DocumentRepoSQLite{db: db}
}

func (r *DocumentRepoSQLite) Save(ctx context.Context, doc *entity.Document) error {
	const q = `
INSERT INTO documents (id, title, content, source, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    title      = excluded.title,
    content    = excluded.content,
    source     = excluded.source,
    updated_at = excluded.updated_at`

	_, err := r.db.ExecContext(ctx, q,
		doc.ID,
		doc.Title,
		doc.Content,
		doc.Source,
		doc.CreatedAt.Format(time.RFC3339Nano),
		doc.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("save document %s: %w", doc.ID, err)
	}
	return nil
}

func (r *DocumentRepoSQLite) FindByID(ctx context.Context, id string) (*entity.Document, error) {
	const q = `SELECT id, title, content, source, created_at, updated_at FROM documents WHERE id = ?`

	row := r.db.QueryRowContext(ctx, q, id)

	doc, err := scanDocument(row)
	if err == sql.ErrNoRows {
		return nil, pkgerrors.NotFound(fmt.Sprintf("document %s", id))
	}
	if err != nil {
		return nil, fmt.Errorf("find document %s: %w", id, err)
	}
	return doc, nil
}

func (r *DocumentRepoSQLite) FindAll(ctx context.Context) ([]*entity.Document, error) {
	const q = `SELECT id, title, content, source, created_at, updated_at FROM documents ORDER BY created_at DESC`

	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("find all documents: %w", err)
	}
	defer rows.Close()

	var docs []*entity.Document
	for rows.Next() {
		doc, err := scanDocument(rows)
		if err != nil {
			return nil, fmt.Errorf("scan document: %w", err)
		}
		docs = append(docs, doc)
	}
	return docs, rows.Err()
}

func (r *DocumentRepoSQLite) Delete(ctx context.Context, id string) error {
	const q = `DELETE FROM documents WHERE id = ?`

	res, err := r.db.ExecContext(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete document %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return pkgerrors.NotFound(fmt.Sprintf("document %s", id))
	}
	return nil
}

// scanner is satisfied by both *sql.Row and *sql.Rows.
type scanner interface {
	Scan(dest ...any) error
}

func scanDocument(s scanner) (*entity.Document, error) {
	var doc entity.Document
	var createdStr, updatedStr string

	if err := s.Scan(&doc.ID, &doc.Title, &doc.Content, &doc.Source, &createdStr, &updatedStr); err != nil {
		return nil, err
	}

	var err error
	if doc.CreatedAt, err = time.Parse(time.RFC3339Nano, createdStr); err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	if doc.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedStr); err != nil {
		return nil, fmt.Errorf("parse updated_at: %w", err)
	}
	return &doc, nil
}
