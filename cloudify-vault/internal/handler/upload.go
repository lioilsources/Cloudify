package handler

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	vdb "github.com/ol1n/cloudify-vault/internal/db"
	"github.com/ol1n/cloudify-vault/internal/jobs"
	"github.com/ol1n/cloudify-vault/internal/nntp"
	"github.com/ol1n/cloudify-vault/internal/sse"
)

const maxUploadSize = 4 << 30 // 4 GiB

type UploadDeps struct {
	Queries    *vdb.Queries
	Broker     *sse.Broker
	Worker     *jobs.Worker
	NNTP       *nntp.Client
	TmpDir     string
	NZBDir     string
	Poster     string
	ShareTTL   time.Duration
	PublicBase string
}

type UploadHandler struct{ deps UploadDeps }

func NewUploadHandler(deps UploadDeps) *UploadHandler { return &UploadHandler{deps: deps} }

func (h *UploadHandler) Mount(r chi.Router) {
	r.Post("/upload/gallery", h.upload(vdb.ArtifactTypeGallery))
	r.Post("/upload/directory", h.upload(vdb.ArtifactTypeDirectory))
	r.Post("/upload/file", h.upload(vdb.ArtifactTypeFile))
	r.Get("/upload/{job_id}/status", h.status)
}

func (h *UploadHandler) upload(artifactType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "bad multipart", http.StatusBadRequest)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "file required", http.StatusBadRequest)
			return
		}
		defer file.Close()

		if header.Size > maxUploadSize {
			http.Error(w, "file too large", http.StatusRequestEntityTooLarge)
			return
		}

		metadataJSON := r.FormValue("metadata")

		if err := os.MkdirAll(h.deps.TmpDir, 0o755); err != nil {
			http.Error(w, "tmp dir", http.StatusInternalServerError)
			return
		}
		jobID := uuid.New().String()
		tmpPath := filepath.Join(h.deps.TmpDir, jobID)

		out, err := os.Create(tmpPath)
		if err != nil {
			http.Error(w, "tmp create", http.StatusInternalServerError)
			return
		}
		size, err := io.Copy(out, io.LimitReader(file, maxUploadSize+1))
		out.Close()
		if err != nil || size > maxUploadSize {
			os.Remove(tmpPath)
			http.Error(w, "write failed", http.StatusInternalServerError)
			return
		}

		contentType := header.Header.Get("Content-Type")
		if contentType == "" {
			contentType = sniffContentType(tmpPath)
		}
		filename := sanitizeFilename(header.Filename)

		if err := h.deps.Queries.InsertArtifact(r.Context(),
			jobID, artifactType, filename, contentType, size, metadataJSON); err != nil {
			slog.Error("insert artifact", "err", err)
			os.Remove(tmpPath)
			http.Error(w, "db error", http.StatusInternalServerError)
			return
		}
		if err := h.deps.Queries.InsertJob(r.Context(), jobID, jobID, vdb.JobTypeUpload, tmpPath); err != nil {
			slog.Error("insert job", "err", err)
			os.Remove(tmpPath)
			http.Error(w, "db error", http.StatusInternalServerError)
			return
		}

		j := &jobs.UploadJob{
			JobID:      jobID,
			ArtifactID: jobID,
			Filename:   filename,
			TmpPath:    tmpPath,
			NZBDir:     h.deps.NZBDir,
			Poster:     h.deps.Poster,
			Newsgroup:  h.deps.NNTP.Newsgroup(),
			ShareTTL:   h.deps.ShareTTL,
			PublicBase: h.deps.PublicBase,
			Client:     h.deps.NNTP,
			Worker:     h.deps.Worker,
			Queries:    h.deps.Queries,
		}
		h.deps.Worker.Submit(r.Context(), j)

		writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
	}
}

func (h *UploadHandler) status(w http.ResponseWriter, r *http.Request) {
	jobID := chi.URLParam(r, "job_id")
	streamJobStatus(w, r, h.deps.Queries, h.deps.Broker, jobID)
}
