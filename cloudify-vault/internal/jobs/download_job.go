package jobs

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ol1n/cloudify-vault/internal/nntp"
)

type DownloadJob struct {
	JobID       string
	ArtifactID  string
	Filename    string
	ContentType string
	NZBPath     string
	FilesDir    string
	ShareToken  string
	PublicBase  string

	Client *nntp.Client
	Worker *Worker
}

func (j *DownloadJob) ID() string { return j.JobID }

func (j *DownloadJob) Run(ctx context.Context) error {
	outDir := filepath.Join(j.FilesDir, j.ArtifactID)
	outPath := filepath.Join(outDir, j.Filename)

	// Reuse already-reconstructed file if present.
	if _, err := os.Stat(outPath); err == nil {
		url := fmt.Sprintf("%s/files/%s/%s", strings.TrimRight(j.PublicBase, "/"), j.ShareToken, j.Filename)
		j.Worker.Done(ctx, j.JobID, Event{
			DownloadURL: url,
			ContentType: j.ContentType,
			ArtifactID:  j.ArtifactID,
		})
		return nil
	}

	raw, err := os.ReadFile(j.NZBPath)
	if err != nil {
		return fmt.Errorf("read nzb: %w", err)
	}
	parsed, err := nntp.ParseNZB(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	if len(parsed.Files) == 0 || len(parsed.Files[0].Segments.Segment) == 0 {
		return fmt.Errorf("nzb: no segments")
	}
	segments := parsed.Files[0].Segments.Segment
	sort.Slice(segments, func(i, k int) bool { return segments[i].Number < segments[k].Number })

	var body bytes.Buffer
	for idx, seg := range segments {
		articleBody, err := j.Client.FetchBody(ctx, seg.MsgID)
		if err != nil {
			return fmt.Errorf("fetch segment %d: %w", seg.Number, err)
		}
		dec, err := nntp.YEncDecode(bytes.NewReader(articleBody))
		if err != nil {
			return fmt.Errorf("decode segment %d: %w", seg.Number, err)
		}
		body.Write(dec.Data)
		pct := int(float64(idx+1) / float64(len(segments)) * 90.0)
		j.Worker.Progress(ctx, j.JobID, pct)
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("files dir: %w", err)
	}
	if err := os.WriteFile(outPath, body.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	url := fmt.Sprintf("%s/files/%s/%s", strings.TrimRight(j.PublicBase, "/"), j.ShareToken, j.Filename)
	j.Worker.Done(ctx, j.JobID, Event{
		DownloadURL: url,
		ContentType: j.ContentType,
		ArtifactID:  j.ArtifactID,
	})
	return nil
}
