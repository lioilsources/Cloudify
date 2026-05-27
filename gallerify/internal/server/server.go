package server

import (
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
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/ol1n/gallerify/internal/skin"
)

type GalleryItem struct {
	Filename string `json:"filename"`
	Caption  string `json:"caption"`
	Order    int    `json:"order"`
}

type GalleryMeta struct {
	Title string        `json:"title"`
	Items []GalleryItem `json:"items"`
}

// Serve starts a local HTTP gallery server and opens the browser.
// metaPath is optional path to a metadata.json file.
func Serve(dir, skinName, metaPath string, port int) error {
	if err := skin.Validate(skinName); err != nil {
		return err
	}

	meta, err := buildMeta(dir, metaPath)
	if err != nil {
		return err
	}

	skinFS, err := skin.Sub(skinName)
	if err != nil {
		return fmt.Errorf("skin %q: %w", skinName, err)
	}

	indexTmpl, err := loadIndexTemplate(skinFS)
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return fmt.Errorf("listen :%d: %w", port, err)
	}

	mux := http.NewServeMux()

	// Serve skin assets (style.css, viewer.js).
	mux.Handle("/style.css", serveFileFromFS(skinFS, "style.css", "text/css"))
	mux.Handle("/viewer.js", serveFileFromFS(skinFS, "viewer.js", "application/javascript"))

	// Serve photo files from the gallery directory.
	mux.Handle("/photos/", http.StripPrefix("/photos/", http.FileServer(http.Dir(dir))))

	// Serve the rendered index.
	itemsJSON, _ := json.Marshal(meta.Items)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		data := struct {
			Title     string
			ItemCount int
			ItemsJSON template.JS
		}{
			Title:     meta.Title,
			ItemCount: len(meta.Items),
			ItemsJSON: template.JS(itemsJSON),
		}
		if err := indexTmpl.Execute(w, data); err != nil {
			log.Printf("template: %v", err)
		}
	})

	addr := fmt.Sprintf("http://localhost:%d", listener.Addr().(*net.TCPAddr).Port)
	fmt.Printf("Gallerify serving %q (skin: %s)\n%s\n", meta.Title, skinName, addr)
	openBrowser(addr)

	return http.Serve(listener, mux)
}

func buildMeta(dir, metaPath string) (*GalleryMeta, error) {
	meta := &GalleryMeta{Title: filepath.Base(dir)}

	if metaPath != "" {
		data, err := os.ReadFile(metaPath)
		if err != nil {
			return nil, fmt.Errorf("metadata: %w", err)
		}
		if err := json.Unmarshal(data, meta); err != nil {
			return nil, fmt.Errorf("metadata json: %w", err)
		}
	}

	if len(meta.Items) == 0 {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, fmt.Errorf("read dir: %w", err)
		}
		for i, e := range entries {
			if e.IsDir() {
				continue
			}
			if isImage(e.Name()) {
				meta.Items = append(meta.Items, GalleryItem{
					Filename: e.Name(),
					Order:    i,
				})
			}
		}
		sort.Slice(meta.Items, func(i, j int) bool {
			return meta.Items[i].Filename < meta.Items[j].Filename
		})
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

func loadIndexTemplate(skinFS fs.FS) (*template.Template, error) {
	f, err := skinFS.Open("index.html")
	if err != nil {
		return nil, fmt.Errorf("skin index.html: %w", err)
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	return template.New("index").Parse(string(raw))
}

func serveFileFromFS(fsys fs.FS, name, contentType string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, err := fsys.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", contentType)
		io.Copy(w, f)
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
	go exec.Command(cmd, args...).Start()
}
