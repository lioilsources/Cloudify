package build

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ol1n/gallerify/internal/server"
	"github.com/ol1n/gallerify/internal/skin"
)

type Target struct {
	GOOS   string
	GOARCH string
	Suffix string
}

var platformTargets = map[string][]Target{
	"darwin":  {{"darwin", "arm64", ""}, {"darwin", "amd64", ""}},
	"windows": {{"windows", "amd64", ".exe"}},
	"linux":   {{"linux", "amd64", ""}},
	"all": {
		{"darwin", "arm64", ""},
		{"darwin", "amd64", ""},
		{"windows", "amd64", ".exe"},
		{"linux", "amd64", ""},
	},
}

// Options for Build.
type Options struct {
	Dir      string
	SkinName string
	MetaPath string
	Output   string
	Platform string
	Title    string
}

// Build generates cross-compiled gallery binaries for the given options.
// Returns paths of created binaries.
func Build(opts Options) ([]string, error) {
	if err := skin.Validate(opts.SkinName); err != nil {
		return nil, err
	}

	targets, ok := platformTargets[opts.Platform]
	if !ok {
		return nil, fmt.Errorf("unknown platform %q: choose from %v",
			opts.Platform, []string{"darwin", "windows", "linux", "all"})
	}

	if _, err := os.Stat(opts.Dir); err != nil {
		return nil, fmt.Errorf("gallery dir %q: %w", opts.Dir, err)
	}

	if err := os.MkdirAll(opts.Output, 0o755); err != nil {
		return nil, fmt.Errorf("output dir: %w", err)
	}

	title := opts.Title
	if title == "" {
		title = filepath.Base(opts.Dir)
	}

	meta, err := buildMeta(opts.Dir, opts.MetaPath, title)
	if err != nil {
		return nil, err
	}

	tmpDir, err := os.MkdirTemp("", "gallerify-build-*")
	if err != nil {
		return nil, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	if err := scaffoldProject(tmpDir, opts.Dir, opts.SkinName, meta); err != nil {
		return nil, err
	}

	// go mod init + tidy in tmpDir.
	if err := runCmd(tmpDir, "go", "mod", "init", "gallery"); err != nil {
		return nil, fmt.Errorf("go mod init: %w", err)
	}
	if err := runCmd(tmpDir, "go", "mod", "tidy"); err != nil {
		return nil, fmt.Errorf("go mod tidy: %w", err)
	}

	basename := strings.ReplaceAll(filepath.Base(opts.Dir), " ", "_") + "-" + opts.SkinName

	var outputs []string
	for _, t := range targets {
		outName := fmt.Sprintf("%s-%s-%s%s", basename, t.GOOS, t.GOARCH, t.Suffix)
		outPath := filepath.Join(opts.Output, outName)

		env := append(os.Environ(),
			"GOOS="+t.GOOS,
			"GOARCH="+t.GOARCH,
			"CGO_ENABLED=0",
		)
		cmd := exec.Command("go", "build", "-o", outPath, ".")
		cmd.Dir = tmpDir
		cmd.Env = env
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return outputs, fmt.Errorf("build %s/%s: %w", t.GOOS, t.GOARCH, err)
		}
		outputs = append(outputs, outPath)
		fmt.Printf("  → %s\n", outPath)
	}
	return outputs, nil
}

func CurrentPlatform() string {
	return runtime.GOOS
}

func scaffoldProject(tmpDir, photoDir, skinName string, meta *server.GalleryMeta) error {
	// Copy skin files.
	skinFS, err := skin.Sub(skinName)
	if err != nil {
		return err
	}
	skinDst := filepath.Join(tmpDir, "skin")
	if err := copyFS(skinFS, skinDst); err != nil {
		return fmt.Errorf("copy skin: %w", err)
	}

	// Copy photo assets.
	assetsDst := filepath.Join(tmpDir, "assets")
	if err := os.MkdirAll(assetsDst, 0o755); err != nil {
		return err
	}
	for _, item := range meta.Items {
		src := filepath.Join(photoDir, item.Filename)
		dst := filepath.Join(assetsDst, item.Filename)
		if err := copyFile(src, dst); err != nil {
			return fmt.Errorf("copy %s: %w", item.Filename, err)
		}
	}

	// Write metadata.json into assets.
	metaJSON, err := json.MarshalIndent(meta.Items, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(assetsDst, "metadata.json"), metaJSON, 0o644); err != nil {
		return err
	}

	// Write main.go from embedded template.
	mainGo := buildMainGo(meta.Title)
	return os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(mainGo), 0o644)
}

func buildMeta(dir, metaPath, title string) (*server.GalleryMeta, error) {
	meta := &server.GalleryMeta{Title: title}

	if metaPath != "" {
		data, err := os.ReadFile(metaPath)
		if err != nil {
			return nil, fmt.Errorf("metadata: %w", err)
		}
		if err := json.Unmarshal(data, meta); err != nil {
			return nil, fmt.Errorf("metadata json: %w", err)
		}
		return meta, nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read dir: %w", err)
	}
	for i, e := range entries {
		if !e.IsDir() && isImage(e.Name()) {
			meta.Items = append(meta.Items, server.GalleryItem{
				Filename: e.Name(),
				Order:    i,
			})
		}
	}
	return meta, nil
}

func isImage(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".heic", ".bmp", ".tiff":
		return true
	}
	return false
}

func copyFS(fsys fs.FS, dst string) error {
	return fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dst, filepath.FromSlash(path))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		f, err := fsys.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, f)
		return err
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func runCmd(dir string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// buildMainGo returns the source code for the self-contained gallery binary.
// The generated binary embeds its own assets and skin at compile time.
func buildMainGo(title string) string {
	escaped := strings.ReplaceAll(title, `"`, `\"`)
	return `package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
)

//go:embed assets/*
//go:embed skin/*
var content embed.FS

type galleryItem struct {
	Filename string ` + "`" + `json:"filename"` + "`" + `
	Caption  string ` + "`" + `json:"caption"` + "`" + `
	Order    int    ` + "`" + `json:"order"` + "`" + `
}

func main() {
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	skinFS, _ := fs.Sub(content, "skin")
	assetsFS, _ := fs.Sub(content, "assets")

	metaData, _ := content.ReadFile("assets/metadata.json")
	var items []galleryItem
	_ = json.Unmarshal(metaData, &items)

	const title = "` + escaped + `"

	indexRaw, _ := readFSFile(skinFS, "index.html")
	tmpl := template.Must(template.New("index").Parse(string(indexRaw)))
	itemsJSON, _ := json.Marshal(items)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = tmpl.Execute(w, struct {
			Title     string
			ItemCount int
			ItemsJSON template.JS
		}{title, len(items), template.JS(itemsJSON)})
	})
	mux.Handle("/style.css", serveFS(skinFS, "style.css", "text/css"))
	mux.Handle("/viewer.js", serveFS(skinFS, "viewer.js", "application/javascript"))
	mux.Handle("/photos/", http.StripPrefix("/photos/", http.FileServer(http.FS(assetsFS))))

	addr := fmt.Sprintf("http://localhost:%d", listener.Addr().(*net.TCPAddr).Port)
	fmt.Printf("` + title + `\n%s\n", addr)
	openBrowser(addr)
	log.Fatal(http.Serve(listener, mux))
}

func readFSFile(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func serveFS(fsys fs.FS, name, ct string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := readFSFile(fsys, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", ct)
		_, _ = w.Write(data)
	})
}

func openBrowser(url string) {
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		cmd, args = "open", []string{url}
	case "windows":
		cmd, args = "cmd", []string{"/c", "start", url}
	default:
		cmd, args = "xdg-open", []string{url}
	}
	go func() { _ = exec.Command(cmd, args...).Start() }()
}
`
}
