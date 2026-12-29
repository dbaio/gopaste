package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dbaio/gopaste/internal/seal"
	"github.com/dbaio/gopaste/internal/store"
)

// manifestSlack is what a manifest may hold beyond the text: JSON, the names
// and types of the files, padding.
const manifestSlack = 16 << 10

var errTooLarge = errors.New("too large")

func (s *Server) maxManifest() int64 { return s.cfg.MaxTextSize + manifestSlack + seal.Overhead }
func (s *Server) maxFile() int64     { return s.cfg.MaxFileSize + seal.Overhead }

// maxUpload bounds the whole multipart body of a new secret.
func (s *Server) maxUpload() int64 {
	return s.maxManifest() + int64(s.cfg.MaxFiles)*s.maxFile() + 64<<10
}

// keyHash reads a base64url key or proof and returns the hex SHA-256 the store
// keeps of it, or "" when it is malformed.
func keyHash(s string) string {
	b, err := seal.DecodeKey(strings.TrimSpace(s), seal.ProofSize)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func sameHash(a, b string) bool {
	return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// readPart reads up to limit bytes of a part, or fails with errTooLarge.
func readPart(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errTooLarge
	}
	return b, nil
}

// POST /api/secrets, multipart/form-data:
//
//	manifest  the sealed manifest (required)
//	file      a sealed file, up to MAX_FILES of them, in the manifest's order
//	expires   lifetime in seconds; DEFAULT_TTL when left out
//	views     how many times it can be opened; DEFAULT_VIEWS when left out
//	access    the access key (base64url)
//	password  the password proof (base64url), with a password only
func (s *Server) createSecret(w http.ResponseWriter, r *http.Request) {
	if !s.mayCreate(r) {
		writeError(w, http.StatusForbidden, "creating secrets is not allowed from your network ("+s.clientIP(r)+")")
		return
	}
	if ok, retry, err := s.store.Allow(r.Context(), "create", s.clientIP(r), s.cfg.CreateLimit); err != nil {
		internalError(w, r, err)
		return
	} else if !ok {
		tooManyRequests(w, retry)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, s.maxUpload())
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "send the secret as multipart/form-data")
		return
	}
	in := store.NewSecret{}
	expires, views := -1, -1
	seen := map[string]bool{}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			s.uploadError(w, r, err, "")
			return
		}
		name := part.FormName()
		switch name {
		case "manifest":
			if seen[name] {
				writeError(w, http.StatusBadRequest, "one manifest only")
				return
			}
			if in.Manifest, err = readPart(part, s.maxManifest()); err != nil {
				s.uploadError(w, r, err, fmt.Sprintf("the text is larger than %s", sizeText(s.cfg.MaxTextSize)))
				return
			}
		case "file":
			if len(in.Files) >= s.cfg.MaxFiles {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("at most %d files", s.cfg.MaxFiles))
				return
			}
			b, err := readPart(part, s.maxFile())
			if err != nil {
				s.uploadError(w, r, err, fmt.Sprintf("a file is larger than %s", sizeText(s.cfg.MaxFileSize)))
				return
			}
			if len(b) < seal.Overhead {
				writeError(w, http.StatusBadRequest, "a file is not sealed")
				return
			}
			in.Files = append(in.Files, b)
		case "expires", "views", "access", "password":
			if seen[name] {
				writeError(w, http.StatusBadRequest, "repeated field: "+name)
				return
			}
			b, err := readPart(part, 128)
			if err != nil {
				s.uploadError(w, r, err, "field too long: "+name)
				return
			}
			v := strings.TrimSpace(string(b))
			switch name {
			case "expires":
				expires, err = strconv.Atoi(v)
			case "views":
				views, err = strconv.Atoi(v)
			case "access":
				if in.AccessHash = keyHash(v); in.AccessHash == "" {
					err = errors.New("malformed")
				}
			case "password":
				if in.PasswordHash = keyHash(v); in.PasswordHash == "" {
					err = errors.New("malformed")
				}
			}
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid "+name)
				return
			}
		default:
			writeError(w, http.StatusBadRequest, "unknown field: "+name)
			return
		}
		seen[name] = true
		part.Close()
	}

	if !seen["expires"] {
		expires = int(s.cfg.DefaultTTL.Seconds())
	}
	if !seen["views"] {
		views = s.cfg.DefaultViews
	}
	maxTTL := int(s.cfg.MaxTTL.Seconds())
	switch {
	case len(in.Manifest) < seal.Overhead:
		writeError(w, http.StatusBadRequest, "the manifest is missing or not sealed")
		return
	case in.AccessHash == "":
		writeError(w, http.StatusBadRequest, "the access key is missing")
		return
	case expires < 60 || expires > maxTTL:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("expires must be between 60 and %d seconds", maxTTL))
		return
	case views < 1 || views > s.cfg.MaxViews:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("views must be between 1 and %d", s.cfg.MaxViews))
		return
	}
	in.TTL = time.Duration(expires) * time.Second
	in.MaxViews = views

	manage := make([]byte, seal.ProofSize)
	_, _ = rand.Read(manage)
	manageKey := seal.EncodeKey(manage)
	in.ManageHash = keyHash(manageKey)

	id, expiresAt, err := s.store.Create(r.Context(), in)
	if errors.Is(err, store.ErrFull) {
		writeError(w, http.StatusInsufficientStorage, "the server is out of space for secrets, try again later")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	size := int64(len(in.Manifest))
	for _, f := range in.Files {
		size += int64(len(f))
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         id,
		"manage_key": manageKey,
		"expires_at": expiresAt.UTC(),
		"max_views":  views,
		"password":   in.PasswordHash != "",
		"files":      len(in.Files),
		"size":       size,
	})
}

func (s *Server) uploadError(w http.ResponseWriter, r *http.Request, err error, tooLarge string) {
	var mbe *http.MaxBytesError
	switch {
	case errors.Is(err, errTooLarge) && tooLarge != "":
		writeError(w, http.StatusRequestEntityTooLarge, tooLarge)
	case errors.As(err, &mbe):
		writeError(w, http.StatusRequestEntityTooLarge, "the secret is too large")
	case errors.Is(err, errTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "too large")
	default:
		if r.Context().Err() == nil {
			writeError(w, http.StatusBadRequest, "malformed upload")
		}
	}
}

func sizeText(n int64) string {
	switch {
	case n >= 1<<20 && n%(1<<20) == 0:
		return strconv.FormatInt(n>>20, 10) + " MB"
	case n >= 1<<10 && n%(1<<10) == 0:
		return strconv.FormatInt(n>>10, 10) + " KB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

type secretJSON struct {
	ID        string     `json:"id"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
	MaxViews  int        `json:"max_views"`
	Views     int        `json:"views"`
	Password  bool       `json:"password"`
	Files     int        `json:"files"`
	Size      int64      `json:"size"`
	DeletedBy string     `json:"deleted_by,omitempty"`

	// The view that burned it, unless the view log is off.
	LastView *store.View `json:"last_view,omitempty"`

	// For the creator only.
	FailedAttempts *int         `json:"failed_attempts,omitempty"`
	Log            []store.View `json:"log,omitempty"`
}

// GET /api/secrets/{id} describes a secret, never its content, to whoever
// shows its access key (X-Access-Key: from the link) or its manage key
// (X-Manage-Key: given to its creator), who also gets the view log. Once it is
// burned, both get its last view, so that a recipient who didn't open it can
// tell who did. Without either key, a secret is "not found", like one that
// never existed.
func (s *Server) getSecret(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !store.ValidID(id) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	sec, err := s.store.Get(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	manager := sameHash(keyHash(r.Header.Get("X-Manage-Key")), sec.ManageHash)
	if !manager && !sameHash(keyHash(r.Header.Get("X-Access-Key")), sec.AccessHash) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	out := secretJSON{
		ID: sec.ID, Status: sec.Status, CreatedAt: sec.CreatedAt, ExpiresAt: sec.ExpiresAt, EndedAt: sec.EndedAt,
		MaxViews: sec.MaxViews, Views: sec.Views, Password: sec.Password, Files: sec.Files, Size: sec.Size,
		DeletedBy: sec.DeletedBy,
	}
	showLast := s.cfg.ViewLog && sec.Status == store.Burned
	if manager || showLast {
		views, err := s.store.Views(r.Context(), id)
		if err != nil {
			internalError(w, r, err)
			return
		}
		if manager {
			out.FailedAttempts = &sec.Failures
			out.Log = views
		}
		if showLast && len(views) > 0 {
			out.LastView = &views[0]
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /api/secrets/{id}/open {"access": "…", "password": "…"} uses up a
// view and answers with the sealed blobs. It is a POST so that nothing that
// merely follows links (chat previews, mail scanners) can burn a secret.
func (s *Server) openSecret(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Access   string `json:"access"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	access := keyHash(body.Access)
	if !store.ValidID(id) || access == "" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	password := ""
	if body.Password != "" {
		if password = keyHash(body.Password); password == "" {
			writeError(w, http.StatusBadRequest, "malformed password proof")
			return
		}
	}
	view := store.View{At: time.Now().UTC().Truncate(time.Second)}
	if s.cfg.ViewLog {
		view.IP = s.clientIP(r)
		view.UserAgent = truncate(r.UserAgent(), 256)
	}

	res, err := s.store.Open(r.Context(), id, access, password, view, s.cfg.MaxAttempts)
	if err != nil {
		refuse(w, r, err)
		return
	}
	files := res.Files
	if files == nil {
		files = [][]byte{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"manifest":  res.Manifest,
		"files":     files,
		"views":     res.Views,
		"max_views": res.MaxViews,
		"burned":    res.Burned,
	})
}

// refuse answers for an error of the store: a secret that isn't there (or
// that the caller may not know of), a missing or wrong password, an ended one.
func refuse(w http.ResponseWriter, r *http.Request, err error) {
	var wrong *store.WrongPasswordError
	var ended *store.EndedError
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, store.ErrPasswordRequired):
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "this secret needs a password", "status": 401, "password_required": true})
	case errors.As(err, &wrong):
		out := map[string]any{"error": "wrong password", "status": 401}
		if wrong.Left >= 0 {
			out["attempts_left"] = wrong.Left
		}
		writeJSON(w, http.StatusUnauthorized, out)
	case errors.As(err, &ended):
		writeJSON(w, http.StatusGone, map[string]any{"error": endedText(ended.Status), "status": 410, "state": ended.Status})
	default:
		internalError(w, r, err)
	}
}

// DELETE /api/secrets/{id} destroys a secret before it is used up or expires,
// for its creator (X-Manage-Key) or for a recipient, who shows what opens it:
// X-Access-Key from the link, and X-Password-Proof when it has a password. A
// recipient's wrong password counts as one tried to open it.
func (s *Server) deleteSecret(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !store.ValidID(id) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	var err error
	if manage := r.Header.Get("X-Manage-Key"); manage != "" {
		hash := keyHash(manage)
		if hash == "" {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		err = s.store.Delete(r.Context(), id, hash)
	} else {
		access := keyHash(r.Header.Get("X-Access-Key"))
		if access == "" {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		password := ""
		if proof := r.Header.Get("X-Password-Proof"); proof != "" {
			if password = keyHash(proof); password == "" {
				writeError(w, http.StatusBadRequest, "malformed password proof")
				return
			}
		}
		err = s.store.Burn(r.Context(), id, access, password, s.cfg.MaxAttempts)
	}
	if err != nil {
		refuse(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func endedText(status string) string {
	switch status {
	case store.Burned:
		return "this secret was already viewed and destroyed"
	case store.Deleted:
		return "this secret was deleted"
	case store.Locked:
		return "this secret was destroyed after too many wrong passwords"
	}
	return "this secret is gone"
}

// decodeJSON reads a small JSON body into v, answering 400 itself on failure.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
