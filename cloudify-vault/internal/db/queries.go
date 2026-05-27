package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrNotFound = errors.New("not found")

const (
	ArtifactTypeGallery   = "gallery"
	ArtifactTypeDirectory = "directory"
	ArtifactTypeFile      = "file"
)

const (
	StatusUploading = "uploading"
	StatusReady     = "ready"
	StatusFailed    = "failed"
)

const (
	JobQueued  = "queued"
	JobRunning = "running"
	JobDone    = "done"
	JobFailed  = "failed"
)

const (
	JobTypeUpload   = "upload"
	JobTypeDownload = "download"
)

type Artifact struct {
	ID           string
	ArtifactType string
	Filename     string
	ContentType  string
	SizeBytes    int64
	NZBPath      sql.NullString
	MetadataJSON sql.NullString
	Status       string
	CreatedAt    int64
	UpdatedAt    int64
}

type Job struct {
	ID         string
	ArtifactID string
	Type       string
	Status     string
	Progress   int
	ErrorMsg   sql.NullString
	ResultURL  sql.NullString
	TmpPath    sql.NullString
	CreatedAt  int64
	UpdatedAt  int64
}

type ShareToken struct {
	Token         string
	ArtifactID    string
	ExpiresAt     int64
	DownloadCount int
	CreatedAt     int64
}

type Queries struct {
	db *sql.DB
}

func New(d *sql.DB) *Queries { return &Queries{db: d} }

func (q *Queries) DB() *sql.DB { return q.db }

// --- artifacts ---

func (q *Queries) InsertArtifact(ctx context.Context, id, artifactType, filename, contentType string, size int64, metadataJSON string) error {
	var meta sql.NullString
	if metadataJSON != "" {
		meta = sql.NullString{String: metadataJSON, Valid: true}
	}
	_, err := q.db.ExecContext(ctx, `
		INSERT INTO artifacts(id, artifact_type, filename, content_type, size_bytes, metadata_json, status)
		VALUES(?, ?, ?, ?, ?, ?, 'uploading')
	`, id, artifactType, filename, contentType, size, meta)
	return err
}

func (q *Queries) GetArtifact(ctx context.Context, id string) (*Artifact, error) {
	var a Artifact
	err := q.db.QueryRowContext(ctx, `
		SELECT id, artifact_type, filename, content_type, size_bytes, nzb_path, metadata_json,
		       status, created_at, updated_at
		  FROM artifacts WHERE id = ?
	`, id).Scan(&a.ID, &a.ArtifactType, &a.Filename, &a.ContentType, &a.SizeBytes,
		&a.NZBPath, &a.MetadataJSON, &a.Status, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a.errWrap(err)
}

func (a *Artifact) errWrap(err error) (*Artifact, error) {
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (q *Queries) PromoteArtifactToReady(ctx context.Context, oldID, newID, nzbPath string) error {
	tx, err := q.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET artifact_id = ? WHERE artifact_id = ?`, newID, oldID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE artifacts SET id = ?, nzb_path = ?, status = 'ready', updated_at = unixepoch() WHERE id = ?`,
		newID, nzbPath, oldID); err != nil {
		return err
	}
	return tx.Commit()
}

func (q *Queries) MarkArtifactFailed(ctx context.Context, id string) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE artifacts SET status='failed', updated_at=unixepoch() WHERE id = ?`, id)
	return err
}

// --- jobs ---

func (q *Queries) InsertJob(ctx context.Context, id, artifactID, jobType, tmpPath string) error {
	var tmp sql.NullString
	if tmpPath != "" {
		tmp = sql.NullString{String: tmpPath, Valid: true}
	}
	_, err := q.db.ExecContext(ctx, `
		INSERT INTO jobs(id, artifact_id, type, status, tmp_path)
		VALUES(?, ?, ?, 'queued', ?)
	`, id, artifactID, jobType, tmp)
	return err
}

func (q *Queries) GetJob(ctx context.Context, id string) (*Job, error) {
	var j Job
	err := q.db.QueryRowContext(ctx, `
		SELECT id, artifact_id, type, status, progress, error_msg, result_url, tmp_path, created_at, updated_at
		  FROM jobs WHERE id = ?
	`, id).Scan(&j.ID, &j.ArtifactID, &j.Type, &j.Status, &j.Progress,
		&j.ErrorMsg, &j.ResultURL, &j.TmpPath, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}

func (q *Queries) UpdateJobStatus(ctx context.Context, id, status string, progress int) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE jobs SET status=?, progress=?, updated_at=unixepoch() WHERE id = ?`,
		status, progress, id)
	return err
}

func (q *Queries) UpdateJobArtifactID(ctx context.Context, id, artifactID string) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE jobs SET artifact_id=?, updated_at=unixepoch() WHERE id = ?`,
		artifactID, id)
	return err
}

func (q *Queries) UpdateJobProgress(ctx context.Context, id string, progress int) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE jobs SET progress=?, updated_at=unixepoch() WHERE id = ?`,
		progress, id)
	return err
}

func (q *Queries) MarkJobDone(ctx context.Context, id, resultURL string) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE jobs SET status='done', progress=100, result_url=?, updated_at=unixepoch() WHERE id = ?`,
		resultURL, id)
	return err
}

func (q *Queries) MarkJobFailed(ctx context.Context, id, msg string) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE jobs SET status='failed', error_msg=?, updated_at=unixepoch() WHERE id = ?`,
		msg, id)
	return err
}

// --- share tokens ---

func (q *Queries) InsertShareToken(ctx context.Context, token, artifactID string, ttl time.Duration) error {
	expires := time.Now().Add(ttl).Unix()
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO share_tokens(token, artifact_id, expires_at) VALUES(?, ?, ?)`,
		token, artifactID, expires)
	return err
}

func (q *Queries) GetShareToken(ctx context.Context, token string) (*ShareToken, error) {
	var t ShareToken
	err := q.db.QueryRowContext(ctx, `
		SELECT token, artifact_id, expires_at, download_count, created_at
		  FROM share_tokens WHERE token = ?
	`, token).Scan(&t.Token, &t.ArtifactID, &t.ExpiresAt, &t.DownloadCount, &t.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (q *Queries) IncrementDownloadCount(ctx context.Context, token string) error {
	_, err := q.db.ExecContext(ctx,
		`UPDATE share_tokens SET download_count = download_count + 1 WHERE token = ?`, token)
	return err
}

func (q *Queries) DeleteExpiredTokens(ctx context.Context, now int64) ([]ShareToken, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT token, artifact_id, expires_at, download_count, created_at FROM share_tokens WHERE expires_at < ?`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var expired []ShareToken
	for rows.Next() {
		var t ShareToken
		if err := rows.Scan(&t.Token, &t.ArtifactID, &t.ExpiresAt, &t.DownloadCount, &t.CreatedAt); err != nil {
			return nil, err
		}
		expired = append(expired, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if _, err := q.db.ExecContext(ctx, `DELETE FROM share_tokens WHERE expires_at < ?`, now); err != nil {
		return nil, err
	}
	return expired, nil
}
