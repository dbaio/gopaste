// Package server implements the HTTP interface: the JSON API and the
// embedded web UI.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/dbaio/gopaste/internal/config"
	"github.com/dbaio/gopaste/internal/store"
)

type Server struct {
	cfg     config.Config
	store   *store.Store
	ui      *staticFiles
	version string
}

func New(cfg config.Config, st *store.Store, ui fs.FS, version string) (*Server, error) {
	files, err := loadStatic(ui, cfg.AppName)
	if err != nil {
		return nil, err
	}
	return &Server{cfg: cfg, store: st, ui: files, version: version}, nil
}

func (s *Server) Handler() http.Handler {
	apiMux := http.NewServeMux()
	apiMux.HandleFunc("POST /api/secrets", s.createSecret)
	apiMux.HandleFunc("GET /api/secrets/{id}", s.getSecret)
	apiMux.HandleFunc("POST /api/secrets/{id}/open", s.openSecret)
	apiMux.HandleFunc("DELETE /api/secrets/{id}", s.deleteSecret)
	apiMux.HandleFunc("GET /api/config", s.appConfig)
	apiMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { writeError(w, http.StatusNotFound, "not found") })

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.Handle("GET /", s.ui)

	// Browsers may not write to the API from another site's pages. The
	// command-line client, which sends no Origin, may.
	api := http.NewCrossOriginProtection().Handler(apiMux)

	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" && !s.allowed(r) {
			s.forbidden(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if ok, retry, err := s.store.Allow(r.Context(), "api", s.clientIP(r), s.cfg.RateLimit); err != nil {
				internalError(w, r, err)
				return
			} else if !ok {
				tooManyRequests(w, retry)
				return
			}
			api.ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
	return s.recoverer(s.logger(secureHeaders(root)))
}

// allowed tells whether the caller is in ALLOWED_NETWORKS.
func (s *Server) allowed(r *http.Request) bool {
	return inNetworks(s.cfg.AllowedNetworks, s.clientIP(r))
}

// mayCreate tells whether the caller is in CREATE_NETWORKS.
func (s *Server) mayCreate(r *http.Request) bool {
	return inNetworks(s.cfg.CreateNetworks, s.clientIP(r))
}

// inNetworks tells whether ip is in one of nets; no nets lets anyone in.
func inNetworks(nets []netip.Prefix, ip string) bool {
	if len(nets) == 0 {
		return true
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, n := range nets {
		if n.Contains(addr) {
			return true
		}
	}
	return false
}

func (s *Server) forbidden(w http.ResponseWriter, r *http.Request) {
	msg := s.cfg.AppName + " is not available from your network (" + s.clientIP(r) + ")."
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusForbidden, msg)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte("403 Forbidden\n\n" + msg + "\n"))
}

// secureHeaders sets what every response carries: nothing here is to be
// framed, indexed, sniffed or sent on as a referrer.
func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		next.ServeHTTP(w, r)
	})
}

// clientIP returns the caller address. Behind TRUST_PROXY=n proxies it takes
// the n-th X-Forwarded-For entry from the right: proxies append to the header,
// so entries further left are whatever the client chose to send.
func (s *Server) clientIP(r *http.Request) string {
	if n := s.cfg.ProxyHops; n > 0 {
		var hops []string
		for _, line := range r.Header.Values("X-Forwarded-For") {
			for part := range strings.SplitSeq(line, ",") {
				if ip := strings.TrimSpace(part); ip != "" {
					hops = append(hops, ip)
				}
			}
		}
		if len(hops) > 0 {
			return hops[max(0, len(hops)-n)]
		}
		if ip := strings.TrimSpace(r.Header.Get("X-Real-Ip")); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) appConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"app_name":          s.cfg.AppName,
		"version":           s.version,
		"public_url":        s.cfg.PublicURL,
		"download_url":      s.cfg.DownloadURL,
		"max_ttl":           int(s.cfg.MaxTTL.Seconds()),
		"default_ttl":       int(s.cfg.DefaultTTL.Seconds()),
		"default_views":     s.cfg.DefaultViews,
		"default_password":  s.cfg.DefaultPassword,
		"default_hide_text": s.cfg.DefaultHideText,
		"max_views":         s.cfg.MaxViews,
		"max_text_size":     s.cfg.MaxTextSize,
		"max_file_size":     s.cfg.MaxFileSize,
		"max_files":         s.cfg.MaxFiles,
		"max_attempts":      s.cfg.MaxAttempts,
		"view_log":          s.cfg.ViewLog,
		"can_create":        s.mayCreate(r),
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "redis": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": s.version})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg, "status": status})
}

func tooManyRequests(w http.ResponseWriter, retry time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retry.Seconds()+0.5))))
	writeError(w, http.StatusTooManyRequests, "too many requests, slow down")
}

// internalError logs err and answers 503: the storage is what fails.
func internalError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusServiceUnavailable, "storage unavailable, please retry")
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the connection.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		p := r.URL.Path
		if p == "/healthz" || strings.HasPrefix(p, "/assets/") {
			return
		}
		slog.Info("http",
			"method", r.Method,
			"path", p,
			"status", rec.status,
			"bytes", rec.bytes,
			"duration", time.Since(start).Round(time.Microsecond).String(),
			"ip", s.clientIP(r),
		)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.Error("panic", "err", v, "stack", string(debug.Stack()))
				writeError(w, http.StatusInternalServerError, "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
