CREATE TABLE IF NOT EXISTS artifacts (
    id              TEXT PRIMARY KEY,
    artifact_type   TEXT NOT NULL DEFAULT 'file',   -- 'gallery' | 'directory' | 'file'
    filename        TEXT NOT NULL,
    content_type    TEXT NOT NULL,
    size_bytes      INTEGER NOT NULL,
    nzb_path        TEXT,
    metadata_json   TEXT,                            -- gallery: {skin, items[{filename,caption,order}]}
    status          TEXT NOT NULL DEFAULT 'uploading',
    created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS jobs (
    id              TEXT PRIMARY KEY,
    artifact_id     TEXT NOT NULL REFERENCES artifacts(id),
    type            TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'queued',
    progress        INTEGER DEFAULT 0,
    error_msg       TEXT,
    result_url      TEXT,
    tmp_path        TEXT,
    created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS share_tokens (
    token           TEXT PRIMARY KEY,
    artifact_id     TEXT NOT NULL REFERENCES artifacts(id),
    expires_at      INTEGER NOT NULL,
    download_count  INTEGER NOT NULL DEFAULT 0,
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_artifacts_status ON artifacts(status);
CREATE INDEX IF NOT EXISTS idx_jobs_artifact    ON jobs(artifact_id);
CREATE INDEX IF NOT EXISTS idx_tokens_expires   ON share_tokens(expires_at);
CREATE INDEX IF NOT EXISTS idx_tokens_artifact  ON share_tokens(artifact_id);
