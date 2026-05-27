package jobs

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"time"

	vdb "github.com/ol1n/cloudify-vault/internal/db"
	"github.com/ol1n/cloudify-vault/internal/nntp"
)

type UploadJob struct {
	JobID      string
	ArtifactID string
	Filename   string
	TmpPath    string
	NZBDir     string
	Poster     string
	Newsgroup  string
	ShareTTL   time.Duration
	PublicBase string

	Client  *nntp.Client
	Worker  *Worker
	Queries *vdb.Queries
}

func (j *UploadJob) ID() string { return j.JobID }

func (j *UploadJob) Run(ctx context.Context) error {
	data, err := os.ReadFile(j.TmpPath)
	if err != nil {
		return fmt.Errorf("read tmp: %w", err)
	}
	totalSize := int64(len(data))
	fileCRC := crc32.ChecksumIEEE(data)

	parts, offsets := nntp.SplitSegments(data, nntp.SegmentSize)
	totalParts := len(parts)
	if totalParts == 0 {
		return fmt.Errorf("upload: empty file")
	}

	segments := make([]nntp.NZBSegment, 0, totalParts)
	for i, part := range parts {
		partNum := i + 1
		body := nntp.YEncEncodeSegment(j.Filename, partNum, totalParts, totalSize, offsets[i], part, fileCRC)
		subject := fmt.Sprintf("[1/1] %s yEnc (%d/%d)", j.Filename, partNum, totalParts)

		msgID, err := j.Client.PostArticle(ctx, subject, body)
		if err != nil {
			return fmt.Errorf("post part %d/%d: %w", partNum, totalParts, err)
		}
		segments = append(segments, nntp.NZBSegment{
			Bytes:  len(body),
			Number: partNum,
			MsgID:  msgID,
		})

		pct := int(float64(partNum) / float64(totalParts) * 90.0)
		j.Worker.Progress(ctx, j.JobID, pct)
	}

	nzb, err := nntp.BuildNZB(j.Filename, j.Newsgroup, j.Poster, totalParts, segments)
	if err != nil {
		return fmt.Errorf("build nzb: %w", err)
	}

	sum := sha256.Sum256(nzb)
	artifactHash := hex.EncodeToString(sum[:])

	if err := os.MkdirAll(j.NZBDir, 0o755); err != nil {
		return fmt.Errorf("nzb dir: %w", err)
	}
	nzbRelPath := artifactHash + ".nzb"
	nzbFullPath := filepath.Join(j.NZBDir, nzbRelPath)
	if err := os.WriteFile(nzbFullPath, nzb, 0o644); err != nil {
		return fmt.Errorf("write nzb: %w", err)
	}

	if err := j.Queries.PromoteArtifactToReady(ctx, j.ArtifactID, artifactHash, nzbRelPath); err != nil {
		return fmt.Errorf("promote artifact: %w", err)
	}
	_ = j.Queries.UpdateJobArtifactID(ctx, j.JobID, artifactHash)
	_ = os.Remove(j.TmpPath)

	token, err := newToken()
	if err != nil {
		return fmt.Errorf("share token: %w", err)
	}
	ttl := j.ShareTTL
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}
	if err := j.Queries.InsertShareToken(ctx, token, artifactHash, ttl); err != nil {
		return fmt.Errorf("insert share token: %w", err)
	}

	shareURL := fmt.Sprintf("%s/share/%s", j.PublicBase, token)
	j.Worker.Done(ctx, j.JobID, Event{ArtifactID: artifactHash, ShareURL: shareURL})
	return nil
}

func newToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
