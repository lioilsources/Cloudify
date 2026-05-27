package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	vdb "github.com/ol1n/cloudify-vault/internal/db"
	"github.com/ol1n/cloudify-vault/internal/jobs"
	"github.com/ol1n/cloudify-vault/internal/nntp"
	"github.com/ol1n/cloudify-vault/internal/sse"
)

type ShareDeps struct {
	Queries    *vdb.Queries
	Broker     *sse.Broker
	Worker     *jobs.Worker
	NNTP       *nntp.Client
	NZBDir     string
	FilesDir   string
	PublicBase string
}

type ShareHandler struct{ deps ShareDeps }

func NewShareHandler(deps ShareDeps) *ShareHandler { return &ShareHandler{deps: deps} }

func (h *ShareHandler) Mount(r chi.Router) {
	r.Get("/share/{token}", h.info)
	r.Post("/share/{token}/download", h.startDownload)
	r.Get("/job/{job_id}/status", h.jobStatus)
	r.Get("/files/{token}/{filename}", h.serveFile)
}

type shareInfoResponse struct {
	ArtifactID   string          `json:"artifact_id"`
	ArtifactType string          `json:"artifact_type"`
	Filename     string          `json:"filename"`
	SizeBytes    int64           `json:"size_bytes"`
	Metadata     json.RawMessage `json:"metadata,omitempty"`
	ExpiresAt    int64           `json:"expires_at"`
}

func (h *ShareHandler) info(w http.ResponseWriter, r *http.Request) {
	tok, artifact, ok := h.resolveToken(w, r)
	if !ok {
		return
	}

	resp := shareInfoResponse{
		ArtifactID:   artifact.ID,
		ArtifactType: artifact.ArtifactType,
		Filename:     artifact.Filename,
		SizeBytes:    artifact.SizeBytes,
		ExpiresAt:    tok.ExpiresAt,
	}
	if artifact.MetadataJSON.Valid {
		resp.Metadata = json.RawMessage(artifact.MetadataJSON.String)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *ShareHandler) startDownload(w http.ResponseWriter, r *http.Request) {
	tok, artifact, ok := h.resolveToken(w, r)
	if !ok {
		return
	}
	if artifact.Status != vdb.StatusReady {
		http.Error(w, "artifact not ready", http.StatusConflict)
		return
	}
	if !artifact.NZBPath.Valid {
		http.Error(w, "nzb missing", http.StatusInternalServerError)
		return
	}

	jobID := uuid.New().String()
	if err := h.deps.Queries.InsertJob(r.Context(), jobID, artifact.ID, vdb.JobTypeDownload, ""); err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}
	_ = h.deps.Queries.IncrementDownloadCount(r.Context(), tok.Token)

	j := &jobs.DownloadJob{
		JobID:       jobID,
		ArtifactID:  artifact.ID,
		Filename:    artifact.Filename,
		ContentType: artifact.ContentType,
		NZBPath:     filepath.Join(h.deps.NZBDir, artifact.NZBPath.String),
		FilesDir:    h.deps.FilesDir,
		ShareToken:  tok.Token,
		PublicBase:  h.deps.PublicBase,
		Client:      h.deps.NNTP,
		Worker:      h.deps.Worker,
	}
	h.deps.Worker.Submit(r.Context(), j)

	writeJSON(w, http.StatusOK, map[string]string{"job_id": jobID})
}

func (h *ShareHandler) jobStatus(w http.ResponseWriter, r *http.Request) {
	jobID := chi.URLParam(r, "job_id")
	streamJobStatus(w, r, h.deps.Queries, h.deps.Broker, jobID)
}

func (h *ShareHandler) serveFile(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	filename := chi.URLParam(r, "filename")

	tok, err := h.deps.Queries.GetShareToken(r.Context(), token)
	if errors.Is(err, vdb.ErrNotFound) {
		http.Error(w, "token not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}
	if tok.ExpiresAt < time.Now().Unix() {
		http.Error(w, "token expired", http.StatusGone)
		return
	}

	if strings.ContainsAny(filename, "/\\") || filename == "" || filename == "." || filename == ".." {
		http.Error(w, "bad filename", http.StatusBadRequest)
		return
	}

	artifact, err := h.deps.Queries.GetArtifact(r.Context(), tok.ArtifactID)
	if err == nil && artifact.ContentType != "" {
		w.Header().Set("Content-Type", artifact.ContentType)
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	http.ServeFile(w, r, filepath.Join(h.deps.FilesDir, tok.ArtifactID, filename))
}

func (h *ShareHandler) resolveToken(w http.ResponseWriter, r *http.Request) (*vdb.ShareToken, *vdb.Artifact, bool) {
	token := chi.URLParam(r, "token")
	tok, err := h.deps.Queries.GetShareToken(r.Context(), token)
	if errors.Is(err, vdb.ErrNotFound) {
		http.Error(w, "token not found", http.StatusNotFound)
		return nil, nil, false
	}
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return nil, nil, false
	}
	if tok.ExpiresAt < time.Now().Unix() {
		http.Error(w, "token expired", http.StatusGone)
		return nil, nil, false
	}
	artifact, err := h.deps.Queries.GetArtifact(r.Context(), tok.ArtifactID)
	if errors.Is(err, vdb.ErrNotFound) {
		http.Error(w, "artifact not found", http.StatusNotFound)
		return nil, nil, false
	}
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return nil, nil, false
	}
	return tok, artifact, true
}
