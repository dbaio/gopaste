package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"html"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// uiCSP locks the app down to its own scripts, and its requests to its own
// server: a decrypted secret has nowhere else to go.
const uiCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; " +
	"object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

const notBuilt = `<!doctype html><meta charset="utf-8"><title>pastego</title>
<body style="font:16px system-ui;padding:3rem;max-width:40rem;margin:auto">
<h1>UI not built</h1><p>The web interface was not embedded in this binary.
Run <code>make build</code> (or <code>docker compose up --build</code>).</p>`

type asset struct {
	body  []byte
	gzip  []byte
	ctype string
	etag  string
}

// staticFiles serves the embedded web UI from memory, pre-compressed.
type staticFiles struct {
	files map[string]*asset
	pages map[string]bool // paths of the single-page app, served index.html
}

// isPage tells whether p is a page of the app: one of its fixed paths, or a
// secret's /s/<id>, which the app checks itself.
func (sf *staticFiles) isPage(p string) bool {
	if id, ok := strings.CutPrefix(p, "/s/"); ok {
		return id != "" && !strings.Contains(id, "/")
	}
	return sf.pages[p]
}

// withTitle puts the app's name in a page's <title>, which shows before the
// app runs: in the tab, and in the preview a chat app makes of a link.
func withTitle(page []byte, name string) []byte {
	start := bytes.Index(page, []byte("<title>"))
	if start < 0 {
		return page
	}
	start += len("<title>")
	end := bytes.Index(page[start:], []byte("</title>"))
	if end < 0 {
		return page
	}
	out := append([]byte{}, page[:start]...)
	out = append(out, html.EscapeString(name)...)
	return append(out, page[start+end:]...)
}

func loadStatic(fsys fs.FS, appName string) (*staticFiles, error) {
	sf := &staticFiles{files: map[string]*asset{}, pages: map[string]bool{"/": true, "/security": true, "/cli": true}}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		if p == "index.html" {
			b = withTitle(b, appName)
		}
		sum := sha256.Sum256(b)
		a := &asset{
			body:  b,
			ctype: mime.TypeByExtension(path.Ext(p)),
			etag:  `"` + hex.EncodeToString(sum[:8]) + `"`,
		}
		if a.ctype == "" {
			a.ctype = http.DetectContentType(b)
		}
		if compressible(a.ctype) && len(b) > 1024 {
			var buf bytes.Buffer
			zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			_, _ = zw.Write(b)
			_ = zw.Close()
			if buf.Len() < len(b) {
				a.gzip = buf.Bytes()
			}
		}
		sf.files["/"+p] = a
		return nil
	})
	if err != nil {
		return nil, err
	}
	if sf.files["/index.html"] == nil {
		sf.files["/index.html"] = &asset{body: withTitle([]byte(notBuilt), appName), ctype: "text/html; charset=utf-8", etag: `"none"`}
	}
	return sf, nil
}

func compressible(ctype string) bool {
	return strings.HasPrefix(ctype, "text/") || strings.Contains(ctype, "javascript") ||
		strings.Contains(ctype, "json") || strings.Contains(ctype, "svg") || strings.Contains(ctype, "xml")
}

func (sf *staticFiles) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if page := strings.TrimSuffix(p, "/"); page != p && sf.isPage(page) {
		// /security/ -> /security: the app picks its page by the exact path.
		if r.URL.RawQuery != "" {
			page += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, page, http.StatusMovedPermanently)
		return
	}
	page := sf.isPage(p)
	if page {
		p = "/index.html"
	}
	a := sf.files[p]
	if a == nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	h := w.Header()
	h.Set("Content-Type", a.ctype)
	h.Set("Vary", "Accept-Encoding")
	h.Set("ETag", a.etag)
	switch {
	case strings.HasPrefix(p, "/assets/"):
		h.Set("Cache-Control", "public, max-age=31536000, immutable") // hashed file names
	case page || p == "/index.html":
		h.Set("Cache-Control", "no-store")
	default:
		h.Set("Cache-Control", "no-cache")
	}
	if p == "/index.html" {
		h.Set("Content-Security-Policy", uiCSP)
	}
	if match := r.Header.Get("If-None-Match"); match != "" && match == a.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	body := a.body
	if a.gzip != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		body = a.gzip
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}
