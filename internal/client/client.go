// Package client sends and opens secrets on a pastego server, encrypting and
// decrypting them as the browser does.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dbaio/pastego/internal/seal"
)

// Client talks to the server at Base (https://paste.example.com).
type Client struct {
	Base      string
	HTTP      *http.Client // nil = a client with a one-minute timeout
	UserAgent string
}

// APIError is an answer of the server other than success.
type APIError struct {
	Status           int
	Message          string `json:"error"`
	PasswordRequired bool   `json:"password_required"`
	AttemptsLeft     *int   `json:"attempts_left"`
	State            string `json:"state"` // burned, deleted or locked, with 410
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("the server answered %d", e.Status)
	}
	return e.Message
}

type File struct {
	Name string
	Type string
	Data []byte
}

type SendOptions struct {
	Text     string
	Files    []File
	Expires  time.Duration // 0 = the server's default (DEFAULT_TTL)
	Views    int           // 0 = the server's default (DEFAULT_VIEWS)
	Password string        // "" = none
	Mask     bool
}

// Defaults is what a server gives a new secret unless told otherwise.
type Defaults struct {
	TTL      time.Duration
	Views    int
	HideText bool
}

// Defaults asks the server for its defaults.
func (c *Client) Defaults(ctx context.Context) (*Defaults, error) {
	var out struct {
		TTL      int   `json:"default_ttl"`
		Views    int   `json:"default_views"`
		HideText *bool `json:"default_hide_text"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/config", "", nil, nil, &out); err != nil {
		return nil, err
	}
	d := &Defaults{TTL: time.Duration(out.TTL) * time.Second, Views: out.Views, HideText: true}
	if out.HideText != nil {
		d.HideText = *out.HideText
	}
	return d, nil
}

type Sent struct {
	Link      string // with the key: give it to the recipient
	ID        string
	ManageKey string // lets you delete the secret
	ExpiresAt time.Time
	MaxViews  int
	Password  bool
}

// Send encrypts a secret and stores it on the server.
func (c *Client) Send(ctx context.Context, o SendOptions) (*Sent, error) {
	seed := seal.NewSeed()
	keys, err := seal.Derive(seed, o.Password)
	if err != nil {
		return nil, err
	}
	m := seal.Manifest{Text: o.Text, Mask: o.Mask}
	for _, f := range o.Files {
		m.Files = append(m.Files, seal.File{Name: f.Name, Type: f.Type, Size: int64(len(f.Data))})
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	// Left out, they are the server's defaults.
	if o.Expires > 0 {
		_ = mw.WriteField("expires", strconv.Itoa(int(o.Expires.Seconds())))
	}
	if o.Views > 0 {
		_ = mw.WriteField("views", strconv.Itoa(o.Views))
	}
	_ = mw.WriteField("access", seal.EncodeKey(keys.Access))
	if keys.Password != nil {
		_ = mw.WriteField("password", seal.EncodeKey(keys.Password))
	}
	blob := func(field string, data []byte) {
		w, _ := mw.CreateFormFile(field, "blob")
		_, _ = w.Write(data)
	}
	blob("manifest", keys.Seal(m.Encode(), seal.ManifestAAD))
	for i, f := range o.Files {
		blob("file", keys.Seal(f.Data, seal.FileAAD(i)))
	}
	_ = mw.Close()

	var out struct {
		ID        string    `json:"id"`
		ManageKey string    `json:"manage_key"`
		ExpiresAt time.Time `json:"expires_at"`
		MaxViews  int       `json:"max_views"`
		Password  bool      `json:"password"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/secrets", mw.FormDataContentType(), &body, nil, &out); err != nil {
		return nil, err
	}
	return &Sent{
		Link:      strings.TrimRight(c.Base, "/") + "/s/" + out.ID + "#" + seal.EncodeKey(seed),
		ID:        out.ID,
		ManageKey: out.ManageKey,
		ExpiresAt: out.ExpiresAt,
		MaxViews:  out.MaxViews,
		Password:  out.Password,
	}, nil
}

type Received struct {
	Manifest seal.Manifest
	Files    [][]byte // in the order of Manifest.Files
	Views    int
	MaxViews int
	Burned   bool // this was the last view
}

// Open uses up a view of the secret behind link and decrypts it.
func Open(ctx context.Context, hc *http.Client, link, password string) (*Received, error) {
	base, id, seed, err := seal.ParseLink(link)
	if err != nil {
		return nil, err
	}
	if seed == nil {
		return nil, errors.New("the link has no key (the part after #): copy the whole link")
	}
	keys, err := seal.Derive(seed, password)
	if err != nil {
		return nil, err
	}
	req := map[string]string{"access": seal.EncodeKey(keys.Access)}
	if keys.Password != nil {
		req["password"] = seal.EncodeKey(keys.Password)
	}
	payload, _ := json.Marshal(req)
	var out struct {
		Manifest []byte   `json:"manifest"`
		Files    [][]byte `json:"files"`
		Views    int      `json:"views"`
		MaxViews int      `json:"max_views"`
		Burned   bool     `json:"burned"`
	}
	c := &Client{Base: base, HTTP: hc}
	if err := c.do(ctx, http.MethodPost, "/api/secrets/"+id+"/open", "application/json", bytes.NewReader(payload), nil, &out); err != nil {
		return nil, err
	}
	plain, err := keys.Open(out.Manifest, seal.ManifestAAD)
	if err != nil {
		return nil, err
	}
	m, err := seal.DecodeManifest(plain)
	if err != nil {
		return nil, err
	}
	if len(out.Files) != len(m.Files) {
		return nil, fmt.Errorf("the secret lists %d files but holds %d", len(m.Files), len(out.Files))
	}
	r := &Received{Manifest: m, Views: out.Views, MaxViews: out.MaxViews, Burned: out.Burned}
	for i, blob := range out.Files {
		data, err := keys.Open(blob, seal.FileAAD(i))
		if err != nil {
			return nil, err
		}
		r.Files = append(r.Files, data)
	}
	return r, nil
}

// Burn destroys the secret behind link for a recipient, who needs the whole
// link (and the password, if it has one) as to open it. A wrong password
// counts as one tried to open it.
func Burn(ctx context.Context, hc *http.Client, link, password string) error {
	base, id, seed, err := seal.ParseLink(link)
	if err != nil {
		return err
	}
	if seed == nil {
		return errors.New("the link has no key (the part after #): copy the whole link")
	}
	keys, err := seal.Derive(seed, password)
	if err != nil {
		return err
	}
	headers := map[string]string{"X-Access-Key": seal.EncodeKey(keys.Access)}
	if keys.Password != nil {
		headers["X-Password-Proof"] = seal.EncodeKey(keys.Password)
	}
	c := &Client{Base: base, HTTP: hc}
	return c.do(ctx, http.MethodDelete, "/api/secrets/"+id, "", nil, headers, nil)
}

// Delete destroys the secret behind link (the key part may be left out) with
// the manage key its creator got.
func Delete(ctx context.Context, hc *http.Client, link, manageKey string) error {
	base, id, _, err := seal.ParseLink(link)
	if err != nil {
		return err
	}
	c := &Client{Base: base, HTTP: hc}
	return c.do(ctx, http.MethodDelete, "/api/secrets/"+id, "", nil, map[string]string{"X-Manage-Key": manageKey}, nil)
}

func (c *Client) do(ctx context.Context, method, path, ctype string, body io.Reader, headers map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.Base, "/")+path, body)
	if err != nil {
		return err
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	ua := c.UserAgent
	if ua == "" {
		ua = "pastego-cli"
	}
	req.Header.Set("User-Agent", ua)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: time.Minute}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 256<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		e := &APIError{Status: resp.StatusCode}
		_ = json.Unmarshal(data, e)
		return e
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("unexpected answer from %s: %w", c.Base, err)
	}
	return nil
}
