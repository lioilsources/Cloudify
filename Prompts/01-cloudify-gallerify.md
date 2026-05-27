# Cloudify — Implementation Plan

## Context
Cloudify je systém pro upload souborů/složek/galerií na UseNet a sdílení přes share-link.
Příjemce si stáhne obsah zpět na disk a volitelně spustí **Gallerify** — Go CLI, které ze stažené složky obrázků vygeneruje nativní binárku (localhost HTTP server + browser) v daném skinu.

Inspirace: `../Ol1nSuperApp/ol1n-vault` (NNTP klient, yEnc, NZB, job pipeline, SSE, token-based download) — tyto komponenty přebíráme 1:1.

Stage 2: platby (Stripe + NOWPayments) — záměrně MIMO scope.

---

## Architektura (monorepo)

```
cloudify/
├── cloudify-vault/       # Go backend
├── cloudify_app/         # Flutter (iOS + Android + macOS + Windows)
├── gallerify/            # Go CLI — generátor nativních binárních galerie
└── Makefile              # top-level orchestrace
```

---

## 1. cloudify-vault (Go backend, chi router)

### Přebrané 1:1 z ol1n-vault
- `internal/nntp/client.go` — pooled NNTP/TLS connections (max 8)
- `internal/nntp/yenc.go` — yEnc encode/decode, 750 KB segmenty
- `internal/nntp/nzb.go` — NZB XML builder/parser
- `internal/jobs/upload_job.go` — segment → post → NZB
- `internal/jobs/download_job.go` — fetch articles → decode → reconstruct
- `internal/storage/files.go` — token expiration cleanup
- SSE broker pro real-time progress

### Nové endpointy

| Method | Path | Popis |
|--------|------|-------|
| POST | `/upload/gallery` | multipart: ZIP galérie + JSON metadata (pořadí, captions) |
| POST | `/upload/directory` | multipart: ZIP adresářové struktury (zachovává cesty) |
| POST | `/upload/file` | multipart: single velký soubor |
| GET  | `/share/{token}` | info o artefaktu (typ, název, velikost, preview) |
| POST | `/share/{token}/download` | spustí download job, vrátí job_id |
| GET  | `/job/{job_id}/status` | SSE stream progress |
| GET  | `/files/{token}/{filename}` | servuje stažené soubory (path traversal protection) |

### DB schema (SQLite, WAL mode)
```sql
artifacts (id, artifact_type TEXT, filename, size_bytes, nzb_path, metadata_json, status, created_at)
-- artifact_type ∈ 'gallery' | 'directory' | 'file'
jobs      (id, artifact_id, type, status, progress, error_msg, tmp_path)
share_tokens (token TEXT PK, artifact_id, expires_at, download_count)
```

### Upload flow (gallery)
1. Client pošle ZIP + optional form field `metadata` (JSON s pořadím fotek, captions, skin hint)
2. Backend uloží do tmp → yEnc segmenty → NNTP post → NZB uloží
3. Vygeneruje `share_token` (CSPRNG, 64 hex chars, 30-denní TTL) — **uvnitř upload jobu po dokončení**
4. SSE stream vrátí `{ artifact_id, share_url: "https://cloudify.example.com/share/{token}" }`

### Download flow
1. Příjemce otevře share link → `GET /share/{token}` → preview JSON (veřejný endpoint)
2. `POST /share/{token}/download` → job spuštěn, vrátí `job_id`
3. `GET /job/{job_id}/status` SSE stream progress
4. Hotovo → `GET /files/{token}/{filename}` — soubor servován přímo (token = auth)
5. Rekonstruovaný soubor zůstane na disku, dokud share token nevyprší

---

## 2. cloudify_app (Flutter — iOS, Android, macOS, Windows)

### Navigace (bottom nav, 4 tabs)
- **Upload** — výběr typu uploadu + progress
- **Receive** — zadání share linku nebo QR scan → download
- **Library** — mé nahrané artefakty (placeholder Stage 1)
- **Settings** — server URL, API key

### Upload flow (3 typy)
```
UploadTypeScreen
  ├── GalleryUploadFlow    → photo_manager (multi-select z camera roll)
  ├── DirectoryUploadFlow  → file_picker (výběr složky) → zip lokálně
  └── FileUploadFlow       → file_picker (single file, progress bar)
```
- Po výběru: lokální zip (archive package) → multipart upload s progress
- SSE stream → real-time progress bar (0-50% upload, 50-100% UseNet posting)
- Po dokončení: share sheet (`share_plus`) se share URL

### Receive flow
- Zadání URL nebo QR scan (`mobile_scanner`)
- `GET /share/{token}` → zobrazení preview (typ, jméno, velikost)
- `POST /share/{token}/download` → SSE progress → stažení do `getApplicationDocumentsDirectory()`

### Klíčové packages
```yaml
photo_manager: ^3.6.0
photo_manager_image_provider: ^2.1.0
file_picker: ^8.1.4
archive: ^3.6.1
dio: ^5.8.0
share_plus: ^10.0.0
mobile_scanner: ^5.2.3
path_provider: ^2.1.5
shared_preferences: ^2.3.5
```

---

## 3. gallerify (Go CLI)

### Princip — Go cross-compilation
Gallerify **generuje** dočasný Go projekt, zkompiluje ho a výsledek jsou nativní binárky.
Vyžaduje Go toolchain na stroji, kde Gallerify běží.

### Použití
```bash
# Serve locally (preview před buildováním)
gallerify serve ./photos --skin space

# Build nativní binárky pro aktuální platformu
gallerify build ./photos --skin space --output ./dist

# Build pro všechny platformy
gallerify build ./photos --skin space --platform all --output ./dist
# → dist/photos-space-darwin-arm64
# → dist/photos-space-darwin-amd64
# → dist/photos-space-windows-amd64.exe
# → dist/photos-space-linux-amd64
```

### Jak build funguje
1. Gallerify zkopíruje obrázky do `{tmpdir}/assets/`
2. Zkopíruje zvolený skin do `{tmpdir}/skin/`
3. Zapíše `{tmpdir}/metadata.json` (pořadí, captions)
4. Vygeneruje `{tmpdir}/main.go` s `//go:embed assets/* skin/*`
5. `go mod init gallery` + `go mod tidy` v tmpdir
6. Volá `CGO_ENABLED=0 GOOS={target} GOARCH={arch} go build -o {output}`
7. Smaže tmpdir

### Vygenerovaný viewer binary
- Startuje `net/http` server na náhodném portu (`:0`)
- Otevře výchozí browser (`open`/`xdg-open`/`start`)
- Servuje galerii ze své `embed.FS`
- `Ctrl+C` = stop

### Skins (embedded v gallerify binary přes root `embed.go`)
```
gallerify/skins/
├── space/     index.html, style.css, viewer.js  — dark, hvězdy, grid
├── family/    — teplé barvy, serif, 4:3 grid
├── flowers/   — masonry pastel
├── city/      — urban dark, 16:9, grayscale hover
└── friends/   — barevný collage, nepravidelné border-radius
```

Embed pattern: `gallerify/embed.go` (package gallerify) obsahuje `//go:embed skins` a exportuje `SkinsFS embed.FS`.
`cmd/gallerify/main.go` importuje root package a nastaví `skin.FS = gallerify.SkinsFS`.

### Struktura
```
gallerify/
├── embed.go                     # package gallerify — //go:embed skins
├── cmd/gallerify/main.go        # cobra CLI (serve + build commands)
├── internal/
│   ├── build/builder.go         # generuje tmp projekt + volá go build
│   ├── server/server.go         # local serve mode (preview)
│   └── skin/loader.go           # validace + sub-FS
└── skins/                       # skin assets
    ├── space/{index.html,style.css,viewer.js}
    └── ...
```

---

## Repozitářová struktura

```
Cloudify/
├── cloudify-vault/
│   ├── cmd/vault/main.go
│   ├── internal/{nntp,db,sse,jobs,handler,config,storage}/
│   ├── Dockerfile
│   └── Makefile
├── cloudify_app/
│   ├── lib/{core,modules/{upload,receive,library,settings}}/
│   └── pubspec.yaml
├── gallerify/
│   ├── embed.go
│   ├── cmd/gallerify/main.go
│   ├── internal/{build,server,skin}/
│   └── skins/{space,family,flowers,city,friends}/
├── Prompts/
│   └── 01-cloudify-gallerify.md   # tento soubor
├── Makefile
└── .gitignore
```

---

## Stage 1 implementační pořadí

### Krok 1 — cloudify-vault ✅
- NNTP/yEnc/NZB/job pipeline přenesen z ol1n-vault
- Nové endpointy (gallery/directory/file upload), no payment
- Share token generován uvnitř upload jobu (ne handleru)
- DB schema + migrations, Docker, Makefile

### Krok 2 — gallerify CLI ✅
- `serve` příkaz + `build` příkaz
- 5 skinů embedded přes root embed.go
- Go cross-compilation pipeline (darwin/windows/linux/all)

### Krok 3 — cloudify_app Flutter ✅
- 4-tab navigace, upload flow, receive flow, settings
- SSE polling pro job progress
- Flutter analyze: No issues found

### Krok 4 — Monorepo tooling ✅
- Top-level Makefile, .gitignore

---

## Verification (end-to-end test)
```bash
# 1. Spustit vault
NNTP_HOST=news.eweka.nl NNTP_USER=... NNTP_PASS=... make -C cloudify-vault run

# 2. Upload přes curl (test bez mobilu)
curl -X POST http://localhost:8090/upload/file \
  -H "X-Vault-Key: mykey" \
  -F "file=@./testfile.zip"
# → { "job_id": "..." }

# 3. SSE progress
curl http://localhost:8090/upload/{job_id}/status -H "X-Vault-Key: mykey"
# → data: {"status":"done","share_url":"http://localhost:8090/share/abc123..."}

# 4. Share info (veřejné, bez API key)
curl http://localhost:8090/share/abc123...

# 5. Download
curl -X POST http://localhost:8090/share/abc123.../download
curl http://localhost:8090/job/{job_id}/status   # SSE

# 6. Gallerify
gallerify serve ./downloaded-photos --skin space
gallerify build ./downloaded-photos --skin city --output ./dist --platform all
./dist/downloaded-photos-city-darwin-arm64
```

---

## Stage 2 (out of scope)
- Stripe (karty) + NOWPayments (crypto)
- Payment gate před generací share tokenu
- `payment_status` sloupec do `artifacts` tabulky
