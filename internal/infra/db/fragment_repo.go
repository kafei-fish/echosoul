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

var _ repository.FragmentRepository = (*FragmentRepoSQLite)(nil)

// FragmentRepoSQLite implements repository.FragmentRepository with SQLite.
type FragmentRepoSQLite struct {
	db *sql.DB
}

// NewFragmentRepo creates a FragmentRepoSQLite backed by the given sql.DB.
func NewFragmentRepo(db *sql.DB) *FragmentRepoSQLite {
	return &FragmentRepoSQLite{db: db}
}

func (r *FragmentRepoSQLite) SaveBatch(ctx context.Context, fragments []*entity.Fragment) error {
	if len(fragments) == 0 {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO fragments (id, document_id, content, token_count, idx, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    content     = excluded.content,
    token_count = excluded.token_count,
    idx         = excluded.idx`)
	if err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	defer stmt.Close()

	for _, f := range fragments {
		if _, err := stmt.ExecContext(ctx,
			f.ID,
			f.DocumentID,
			f.Content,
			f.TokenCount,
			f.Index,
			f.CreatedAt.Format(time.RFC3339Nano),
		); err != nil {
			return fmt.Errorf("insert fragment %s: %w", f.ID, err)
		}
	}

	return tx.Commit()
}

func (r *FragmentRepoSQLite) FindByID(ctx context.Context, id string) (*entity.Fragment, error) {
	const q = `SELECT id, document_id, content, token_count, idx, created_at FROM fragments WHERE id = ?`

	row := r.db.QueryRowContext(ctx, q, id)
	f, err := scanFragment(row)
	if err == sql.ErrNoRows {
		return nil, pkgerrors.NotFound(fmt.Sprintf("fragment %s", id))
	}
	if err != nil {
		return nil, fmt.Errorf("find fragment %s: %w", id, err)
	}
	return f, nil
}

func (r *FragmentRepoSQLite) FindByDocumentID(ctx context.Context, documentID string) ([]*entity.Fragment, error) {
	const q = `SELECT id, document_id, content, token_count, idx, created_at
FROM fragments WHERE document_id = ? ORDER BY idx`

	rows, err := r.db.QueryContext(ctx, q, documentID)
	if err != nil {
		return nil, fmt.Errorf("find fragments for doc %s: %w", documentID, err)
	}
	defer rows.Close()

	var frags []*entity.Fragment
	for rows.Next() {
		f, err := scanFragment(rows)
		if err != nil {
			return nil, fmt.Errorf("scan fragment: %w", err)
		}
		frags = append(frags, f)
	}
	return frags, rows.Err()
}

func (r *FragmentRepoSQLite) DeleteByDocumentID(ctx context.Context, documentID string) error {
	const q = `DELETE FROM fragments WHERE document_id = ?`

	res, err := r.db.ExecContext(ctx, q, documentID)
	if err != nil {
		return fmt.Errorf("delete fragments for doc %s: %w", documentID, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return pkgerrors.NotFound(fmt.Sprintf("fragments for document %s", documentID))
	}
	return nil
}

func scanFragment(s scanner) (*entity.Fragment, error) {
	var f entity.Fragment
	var createdStr string

	if err := s.Scan(&f.ID, &f.DocumentID, &f.Content, &f.TokenCount, &f.Index, &createdStr); err != nil {
		return nil, err
	}

	var err error
	if f.CreatedAt, err = time.Parse(time.RFC3339Nano, createdStr); err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	return &f, nil
}
