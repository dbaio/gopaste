package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/dbaio/gopaste/internal/client"
	"github.com/dbaio/gopaste/internal/config"
	"github.com/dbaio/gopaste/internal/seal"
	"github.com/dbaio/gopaste/internal/store"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	seal.FastKeysForTesting()
	os.Exit(m.Run())
}

type env struct {
	t   *testing.T
	srv *httptest.Server
	mr  *miniredis.Miniredis
	c   *client.Client
	cfg config.Config
}

func setup(t *testing.T, mutate ...func(*config.Config)) *env {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })

	cfg := config.Config{
		AppName: "Test", MaxTTL: 7 * 24 * time.Hour, DefaultTTL: time.Hour, MaxViews: 100, DefaultViews: 1,
		MaxTextSize: 64 << 10, MaxFileSize: 1 << 20, MaxFiles: 3, MaxAttempts: 3, ViewLog: true, DefaultHideText: true,
	}
	for _, m := range mutate {
		m(&cfg)
	}
	ui := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>ui</title>")},
		"assets/app.js": {Data: []byte(strings.Repeat("console.log(1);", 200))},
	}
	s, err := New(cfg, store.New(rdb), ui, "test")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return &env{t: t, srv: srv, mr: mr, c: &client.Client{Base: srv.URL}, cfg: cfg}
}

func (e *env) send(o client.SendOptions) *client.Sent {
	e.t.Helper()
	if o.Expires == 0 {
		o.Expires = time.Hour
	}
	if o.Views == 0 {
		o.Views = 1
	}
	sent, err := e.c.Send(context.Background(), o)
	if err != nil {
		e.t.Fatalf("send: %v", err)
	}
	return sent
}

func (e *env) open(link, password string) (*client.Received, error) {
	return client.Open(context.Background(), nil, link, password)
}

func (e *env) do(method, path string, body io.Reader, headers ...string) *http.Response {
	e.t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+path, body)
	if err != nil {
		e.t.Fatal(err)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func decode[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

type info struct {
	ID             string       `json:"id"`
	Status         string       `json:"status"`
	ExpiresAt      time.Time    `json:"expires_at"`
	EndedAt        *time.Time   `json:"ended_at"`
	MaxViews       int          `json:"max_views"`
	Views          int          `json:"views"`
	Password       bool         `json:"password"`
	Files          int          `json:"files"`
	Size           int64        `json:"size"`
	DeletedBy      string       `json:"deleted_by"`
	FailedAttempts *int         `json:"failed_attempts"`
	Log            []store.View `json:"log"`
	LastView       *store.View  `json:"last_view"`
}

// info asks for a secret's description with a key header.
func (e *env) info(id, header, key string) (int, info) {
	e.t.Helper()
	resp := e.do("GET", "/api/secrets/"+id, nil, header, key)
	if resp.StatusCode != 200 {
		return resp.StatusCode, info{}
	}
	return 200, decode[info](e.t, resp)
}

func accessOf(t *testing.T, link string) string {
	t.Helper()
	_, _, seed, err := seal.ParseLink(link)
	if err != nil {
		t.Fatal(err)
	}
	k, _ := seal.AccessKey(seed)
	return seal.EncodeKey(k)
}

func apiError(t *testing.T, err error) *client.APIError {
	t.Helper()
	var e *client.APIError
	if !errors.As(err, &e) {
		t.Fatalf("want an API error, got %v", err)
	}
	return e
}

func TestSendAndOpen(t *testing.T) {
	e := setup(t)
	files := []client.File{{Name: "id_ed25519", Data: []byte("-----BEGIN OPENSSH PRIVATE KEY-----")}, {Name: "a.bin", Type: "application/octet-stream", Data: []byte{0, 255, 1}}}
	sent := e.send(client.SendOptions{Text: "db password: hunter2", Files: files, Views: 2, Mask: true})
	if !strings.HasPrefix(sent.Link, e.srv.URL+"/s/"+sent.ID+"#") || !store.ValidID(sent.ID) || sent.MaxViews != 2 || sent.Password {
		t.Fatalf("sent %+v", sent)
	}
	if d := time.Until(sent.ExpiresAt); d < 59*time.Minute || d > time.Hour {
		t.Fatalf("expires in %s", d)
	}

	r, err := e.open(sent.Link, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Manifest.Text != "db password: hunter2" || !r.Manifest.Mask || r.Views != 1 || r.MaxViews != 2 || r.Burned {
		t.Fatalf("first view %+v", r)
	}
	if len(r.Files) != 2 || !bytes.Equal(r.Files[0], files[0].Data) || !bytes.Equal(r.Files[1], files[1].Data) ||
		r.Manifest.Files[0].Name != "id_ed25519" || r.Manifest.Files[1].Type != "application/octet-stream" || r.Manifest.Files[1].Size != 3 {
		t.Fatalf("files %+v %q", r.Manifest.Files, r.Files)
	}
	status, in := e.info(sent.ID, "X-Access-Key", accessOf(t, sent.Link))
	if status != 200 || in.Status != store.Active || in.Views != 1 || in.MaxViews != 2 || in.Files != 2 || in.Password || in.EndedAt != nil {
		t.Fatalf("info %d %+v", status, in)
	}
	if in.Log != nil || in.FailedAttempts != nil {
		t.Fatal("the view log went to a recipient")
	}

	r, err = e.open(sent.Link, "")
	if err != nil || !r.Burned || r.Views != 2 {
		t.Fatalf("last view %+v %v", r, err)
	}
	_, err = e.open(sent.Link, "")
	if ae := apiError(t, err); ae.Status != 410 || ae.State != store.Burned {
		t.Fatalf("third view: %+v", ae)
	}
	status, in = e.info(sent.ID, "X-Access-Key", accessOf(t, sent.Link))
	if status != 200 || in.Status != store.Burned || in.EndedAt == nil || in.Views != 2 {
		t.Fatalf("after burning: %d %+v", status, in)
	}
	// The ciphertext is gone at once; the rest stays until the expiry.
	keys, _ := e.mr.HKeys("paste:{" + sent.ID + "}")
	for _, k := range keys {
		if k == "m" || strings.HasPrefix(k, "f") && k != "files" && k != "failures" {
			t.Errorf("blob %q left behind", k)
		}
	}
	if ttl := e.mr.TTL("paste:{" + sent.ID + "}"); ttl < 59*time.Minute {
		t.Errorf("tombstone TTL %s", ttl)
	}
}

func TestFilesOnly(t *testing.T) {
	e := setup(t)
	sent := e.send(client.SendOptions{Files: []client.File{{Name: "x.txt", Data: []byte("x")}}})
	r, err := e.open(sent.Link, "")
	if err != nil || r.Manifest.Text != "" || string(r.Files[0]) != "x" || !r.Burned {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestPassword(t *testing.T) {
	e := setup(t)
	sent := e.send(client.SendOptions{Text: "launch codes", Password: "orange-cat-42"})
	if !sent.Password {
		t.Fatal("not marked as password protected")
	}

	// No password: refused, and not counted as a wrong one.
	_, err := e.open(sent.Link, "")
	if ae := apiError(t, err); ae.Status != 401 || !ae.PasswordRequired {
		t.Fatalf("without a password: %+v", ae)
	}
	for want := 2; want >= 1; want-- {
		_, err = e.open(sent.Link, "orange-cat-43")
		if ae := apiError(t, err); ae.Status != 401 || ae.AttemptsLeft == nil || *ae.AttemptsLeft != want {
			t.Fatalf("wrong password: %+v", ae)
		}
	}
	_, in := e.info(sent.ID, "X-Manage-Key", sent.ManageKey)
	if in.FailedAttempts == nil || *in.FailedAttempts != 2 || in.Views != 0 || !in.Password {
		t.Fatalf("info %+v", in)
	}
	r, err := e.open(sent.Link, "orange-cat-42")
	if err != nil || r.Manifest.Text != "launch codes" {
		t.Fatalf("right password: %+v %v", r, err)
	}
}

func TestLockedAfterWrongPasswords(t *testing.T) {
	e := setup(t)
	sent := e.send(client.SendOptions{Text: "x", Password: "right"})
	for range 2 {
		if _, err := e.open(sent.Link, "wrong"); apiError(t, err).Status != 401 {
			t.Fatal("not refused")
		}
	}
	_, err := e.open(sent.Link, "wrong")
	if ae := apiError(t, err); ae.Status != 410 || ae.State != store.Locked {
		t.Fatalf("third wrong password: %+v", ae)
	}
	_, err = e.open(sent.Link, "right")
	if ae := apiError(t, err); ae.Status != 410 || ae.State != store.Locked {
		t.Fatalf("right password after locking: %+v", ae)
	}
	if keys, _ := e.mr.HKeys("paste:{" + sent.ID + "}"); slices.Contains(keys, "m") || len(keys) == 0 {
		t.Fatalf("fields left: %v", keys)
	}
}

func TestUnlimitedAttempts(t *testing.T) {
	e := setup(t, func(c *config.Config) { c.MaxAttempts = 0 })
	sent := e.send(client.SendOptions{Text: "x", Password: "right"})
	for range 4 {
		_, err := e.open(sent.Link, "wrong")
		if ae := apiError(t, err); ae.Status != 401 || ae.AttemptsLeft != nil {
			t.Fatalf("%+v", ae)
		}
	}
}

// The ID alone, as in a proxy's log, opens nothing, burns nothing and does
// not even tell that the secret exists.
func TestIDIsNotEnough(t *testing.T) {
	e := setup(t)
	sent := e.send(client.SendOptions{Text: "x"})
	base, id, _, _ := seal.ParseLink(sent.Link)
	forged := base + "/s/" + id + "#" + seal.EncodeKey(seal.NewSeed())
	if _, err := e.open(forged, ""); apiError(t, err).Status != 404 {
		t.Fatal("opened with another key")
	}
	if status, _ := e.info(id, "X-Access-Key", ""); status != 404 {
		t.Fatalf("info without a key: %d", status)
	}
	if status, _ := e.info(id, "X-Access-Key", accessOf(t, forged)); status != 404 {
		t.Fatalf("info with another key: %d", status)
	}
	if status, _ := e.info(id, "X-Manage-Key", accessOf(t, sent.Link)); status != 404 {
		t.Fatal("the access key worked as a manage key")
	}
	resp := e.do("POST", "/api/secrets/"+id+"/open", strings.NewReader(`{}`), "Content-Type", "application/json")
	if resp.StatusCode != 404 {
		t.Fatalf("open without a key: %d", resp.StatusCode)
	}
	if r, err := e.open(sent.Link, ""); err != nil || r.Manifest.Text != "x" {
		t.Fatalf("the real link: %v", err)
	}
}

func TestManage(t *testing.T) {
	e := setup(t)
	sent := e.send(client.SendOptions{Text: "x", Views: 3})
	if _, err := e.open(sent.Link, ""); err != nil {
		t.Fatal(err)
	}
	status, in := e.info(sent.ID, "X-Manage-Key", sent.ManageKey)
	if status != 200 || len(in.Log) != 1 || in.Log[0].IP != "127.0.0.1" || in.Log[0].UserAgent != "gopaste-cli" || in.Log[0].At.IsZero() {
		t.Fatalf("manager's info %d %+v", status, in)
	}

	if err := client.Delete(context.Background(), nil, sent.Link, seal.EncodeKey(seal.NewSeed())); apiError(t, err).Status != 404 {
		t.Fatal("deleted with another key")
	}
	if err := client.Delete(context.Background(), nil, sent.Link, sent.ManageKey); err != nil {
		t.Fatal(err)
	}
	_, err := e.open(sent.Link, "")
	if ae := apiError(t, err); ae.Status != 410 || ae.State != store.Deleted {
		t.Fatalf("open after delete: %+v", ae)
	}
	if err := client.Delete(context.Background(), nil, sent.Link, sent.ManageKey); apiError(t, err).Status != 410 {
		t.Fatal("deleted twice")
	}
	// The creator still sees who viewed it.
	_, in = e.info(sent.ID, "X-Manage-Key", sent.ManageKey)
	if in.Status != store.Deleted || len(in.Log) != 1 {
		t.Fatalf("after delete %+v", in)
	}
}

func TestLastView(t *testing.T) {
	e := setup(t)
	sent := e.send(client.SendOptions{Text: "x", Views: 2})
	access := accessOf(t, sent.Link)
	if _, err := e.open(sent.Link, ""); err != nil {
		t.Fatal(err)
	}
	// While it can still be opened, only its creator sees who did.
	if _, in := e.info(sent.ID, "X-Access-Key", access); in.LastView != nil || in.Log != nil {
		t.Fatalf("active %+v", in)
	}
	if _, err := e.open(sent.Link, ""); err != nil {
		t.Fatal(err)
	}
	// Once burned, the link tells of the last view, and of no other.
	_, in := e.info(sent.ID, "X-Access-Key", access)
	if v := in.LastView; v == nil || v.IP != "127.0.0.1" || v.UserAgent != "gopaste-cli" || v.At.IsZero() {
		t.Fatalf("last view %+v", v)
	}
	if in.Log != nil || in.FailedAttempts != nil {
		t.Fatalf("the creator's details for a recipient %+v", in)
	}
	// The ID alone still tells nothing.
	if status, in := e.info(sent.ID, "X-Access-Key", ""); status != 404 || in.LastView != nil {
		t.Fatalf("without a key: %d %+v", status, in)
	}

	// Deleted before its last view: who read it stays with the creator.
	other := e.send(client.SendOptions{Text: "y", Views: 2})
	if _, err := e.open(other.Link, ""); err != nil {
		t.Fatal(err)
	}
	if err := client.Delete(context.Background(), nil, other.Link, other.ManageKey); err != nil {
		t.Fatal(err)
	}
	if _, in := e.info(other.ID, "X-Access-Key", accessOf(t, other.Link)); in.LastView != nil {
		t.Fatalf("deleted %+v", in)
	}
}

func TestRecipientDeletes(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	sent := e.send(client.SendOptions{Text: "x", Views: 5, Password: "right"})
	if _, err := e.open(sent.Link, "right"); err != nil {
		t.Fatal(err)
	}

	// The ID alone, or the link without its key, deletes nothing.
	id := strings.SplitN(sent.Link, "#", 2)[0]
	if err := client.Burn(ctx, nil, id, "right"); err == nil {
		t.Fatal("deleted without the key")
	}
	other := id + "#" + seal.EncodeKey(seal.NewSeed())
	if err := client.Burn(ctx, nil, other, "right"); apiError(t, err).Status != 404 {
		t.Fatal("deleted with another link")
	}
	// It takes the password too, and a wrong one counts as a try.
	if ae := apiError(t, client.Burn(ctx, nil, sent.Link, "")); ae.Status != 401 || !ae.PasswordRequired {
		t.Fatalf("no password: %+v", ae)
	}
	if ae := apiError(t, client.Burn(ctx, nil, sent.Link, "wrong")); ae.Status != 401 || ae.AttemptsLeft == nil || *ae.AttemptsLeft != 2 {
		t.Fatalf("wrong password: %+v", ae)
	}
	if err := client.Burn(ctx, nil, sent.Link, "right"); err != nil {
		t.Fatal(err)
	}
	_, err := e.open(sent.Link, "right")
	if ae := apiError(t, err); ae.Status != 410 || ae.State != store.Deleted {
		t.Fatalf("open after delete: %+v", ae)
	}
	if ae := apiError(t, client.Burn(ctx, nil, sent.Link, "right")); ae.Status != 410 {
		t.Fatalf("deleted twice: %+v", ae)
	}
	if keys, _ := e.mr.HKeys("paste:{" + sent.ID + "}"); slices.Contains(keys, "m") {
		t.Fatalf("manifest left: %v", keys)
	}

	// Its creator learns who deleted it, and so does whoever holds the link.
	_, in := e.info(sent.ID, "X-Manage-Key", sent.ManageKey)
	if in.Status != store.Deleted || in.DeletedBy != "recipient" || len(in.Log) != 1 || in.FailedAttempts == nil || *in.FailedAttempts != 1 {
		t.Fatalf("creator's info %+v", in)
	}
	if _, in := e.info(sent.ID, "X-Access-Key", accessOf(t, sent.Link)); in.DeletedBy != "recipient" {
		t.Fatalf("recipient's info %+v", in)
	}

	byCreator := e.send(client.SendOptions{Text: "y"})
	if err := client.Delete(ctx, nil, byCreator.Link, byCreator.ManageKey); err != nil {
		t.Fatal(err)
	}
	if _, in := e.info(byCreator.ID, "X-Manage-Key", byCreator.ManageKey); in.DeletedBy != "creator" {
		t.Fatalf("deleted by creator %+v", in)
	}
}

func TestRecipientWrongPasswordsLock(t *testing.T) {
	e := setup(t)
	sent := e.send(client.SendOptions{Text: "x", Password: "right"})
	for range 2 {
		_ = client.Burn(context.Background(), nil, sent.Link, "wrong")
	}
	// Deleting is no way around the count: the third wrong try, to open,
	// destroys it.
	_, err := e.open(sent.Link, "wrong")
	if ae := apiError(t, err); ae.Status != 410 || ae.State != store.Locked {
		t.Fatalf("after wrong passwords: %+v", ae)
	}
}

func TestViewLogOff(t *testing.T) {
	e := setup(t, func(c *config.Config) { c.ViewLog = false })
	sent := e.send(client.SendOptions{Text: "x", Views: 2})
	_, _ = e.open(sent.Link, "")
	_, in := e.info(sent.ID, "X-Manage-Key", sent.ManageKey)
	if len(in.Log) != 1 || in.Log[0].IP != "" || in.Log[0].UserAgent != "" || in.Log[0].At.IsZero() {
		t.Fatalf("%+v", in.Log)
	}
	_, _ = e.open(sent.Link, "")
	if _, in := e.info(sent.ID, "X-Access-Key", accessOf(t, sent.Link)); in.Status != store.Burned || in.LastView != nil {
		t.Fatalf("burned %+v", in)
	}
}

func TestExpiry(t *testing.T) {
	e := setup(t)
	sent := e.send(client.SendOptions{Text: "x", Expires: time.Minute, Views: 5})
	_, _ = e.open(sent.Link, "")
	e.mr.FastForward(61 * time.Second)
	if _, err := e.open(sent.Link, ""); apiError(t, err).Status != 404 {
		t.Fatal("opened after expiring")
	}
	if len(e.mr.Keys()) != 0 {
		t.Fatalf("keys left: %v", e.mr.Keys())
	}
}

// Redis holds neither the text nor anything that decrypts it.
func TestNothingReadableInRedis(t *testing.T) {
	e := setup(t)
	sent := e.send(client.SendOptions{Text: "correct-horse-battery-staple", Files: []client.File{{Name: "secret-name.pem", Data: []byte("file-contents-here")}}, Password: "pw", Views: 2})
	_, _, seed, _ := seal.ParseLink(sent.Link)
	k, _ := seal.Derive(seed, "pw")
	needles := [][]byte{
		[]byte("correct-horse"), []byte("secret-name"), []byte("file-contents"), []byte(sent.ManageKey),
		seed, []byte(seal.EncodeKey(seed)), k.Access, []byte(seal.EncodeKey(k.Access)), k.Password, []byte(seal.EncodeKey(k.Password)),
	}
	_, _ = e.open(sent.Link, "pw")
	for _, key := range e.mr.Keys() {
		var values []string
		switch e.mr.Type(key) {
		case "hash":
			for _, f := range must(e.mr.HKeys(key)) {
				values = append(values, f, e.mr.HGet(key, f))
			}
		case "list":
			values = must(e.mr.List(key))
		default:
			v, _ := e.mr.Get(key)
			values = []string{v}
		}
		for _, v := range values {
			for _, n := range needles {
				if bytes.Contains([]byte(v), n) {
					t.Errorf("%s holds %q", key, n)
				}
			}
		}
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// form posts a raw multipart body to /api/secrets.
func (e *env) form(fields map[string]string, blobs map[string][][]byte, headers ...string) *http.Response {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	for k, list := range blobs {
		for _, b := range list {
			w, _ := mw.CreateFormFile(k, "blob")
			_, _ = w.Write(b)
		}
	}
	_ = mw.Close()
	return e.do("POST", "/api/secrets", &body, append([]string{"Content-Type", mw.FormDataContentType()}, headers...)...)
}

func TestCreateValidation(t *testing.T) {
	e := setup(t)
	access := seal.EncodeKey(seal.NewSeed())
	blob := make([]byte, 300)
	ok := map[string]string{"expires": "3600", "views": "1", "access": access}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range ok {
			m[a] = b
		}
		if v == "" {
			delete(m, k)
		} else {
			m[k] = v
		}
		return m
	}
	manifest := map[string][][]byte{"manifest": {blob}}
	cases := []struct {
		name   string
		fields map[string]string
		blobs  map[string][][]byte
		status int
	}{
		{"valid", ok, manifest, 201},
		{"no manifest", ok, nil, 400},
		{"manifest too short", ok, map[string][][]byte{"manifest": {make([]byte, 10)}}, 400},
		{"two manifests", ok, map[string][][]byte{"manifest": {blob, blob}}, 400},
		{"text too large", ok, map[string][][]byte{"manifest": {make([]byte, e.cfg.MaxTextSize+manifestSlack+seal.Overhead+1)}}, 413},
		{"file too large", ok, map[string][][]byte{"manifest": {blob}, "file": {make([]byte, e.cfg.MaxFileSize+seal.Overhead+1)}}, 413},
		{"largest file", ok, map[string][][]byte{"manifest": {blob}, "file": {make([]byte, e.cfg.MaxFileSize+seal.Overhead)}}, 201},
		{"too many files", ok, map[string][][]byte{"manifest": {blob}, "file": {blob, blob, blob, blob}}, 400},
		{"no access key", with("access", ""), manifest, 400},
		{"short access key", with("access", "abc"), manifest, 400},
		{"bad password proof", with("password", "abc"), manifest, 400},
		{"expires too soon", with("expires", "59"), manifest, 400},
		{"expires too late", with("expires", "604801"), manifest, 400},
		{"expires not a number", with("expires", "1h"), manifest, 400},
		{"no expiry: the default", with("expires", ""), manifest, 201},
		{"no views: the default", with("views", ""), manifest, 201},
		{"empty expiry", with("expires", " "), manifest, 400},
		{"zero views", with("views", "0"), manifest, 400},
		{"too many views", with("views", "101"), manifest, 400},
		{"unknown field", with("text", "plaintext!"), manifest, 400},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if resp := e.form(c.fields, c.blobs); resp.StatusCode != c.status {
				b, _ := io.ReadAll(resp.Body)
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, c.status, b)
			}
		})
	}
	if resp := e.do("POST", "/api/secrets", strings.NewReader(`{"text":"x"}`), "Content-Type", "application/json"); resp.StatusCode != 400 {
		t.Fatalf("JSON body: %d", resp.StatusCode)
	}
}

func TestCrossOrigin(t *testing.T) {
	e := setup(t)
	fields := map[string]string{"expires": "3600", "views": "1", "access": seal.EncodeKey(seal.NewSeed())}
	blobs := map[string][][]byte{"manifest": {make([]byte, 64)}}
	if resp := e.form(fields, blobs, "Sec-Fetch-Site", "cross-site"); resp.StatusCode != 403 {
		t.Fatalf("cross-site: %d", resp.StatusCode)
	}
	if resp := e.form(fields, blobs, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != 201 {
		t.Fatalf("same-origin: %d", resp.StatusCode)
	}
}

func TestNetworks(t *testing.T) {
	ten := netip.MustParsePrefix("10.0.0.0/8")
	e := setup(t, func(c *config.Config) { c.AllowedNetworks = []netip.Prefix{ten} })
	for _, p := range []string{"/", "/api/config", "/s/AAAAAAAAAAAAAAAAAAAAAA"} {
		if resp := e.do("GET", p, nil); resp.StatusCode != 403 {
			t.Errorf("%s from outside: %d", p, resp.StatusCode)
		}
	}
	if resp := e.do("GET", "/healthz", nil); resp.StatusCode != 200 {
		t.Errorf("healthz: %d", resp.StatusCode)
	}
	// X-Forwarded-For counts only behind a trusted proxy.
	if resp := e.do("GET", "/api/config", nil, "X-Forwarded-For", "10.1.2.3"); resp.StatusCode != 403 {
		t.Error("trusted X-Forwarded-For without TRUST_PROXY")
	}

	e = setup(t, func(c *config.Config) {
		c.ProxyHops = 1
		c.AllowedNetworks = []netip.Prefix{ten, netip.MustParsePrefix("192.168.0.0/16")}
		c.CreateNetworks = []netip.Prefix{ten}
	})
	if resp := e.do("GET", "/api/config", nil, "X-Forwarded-For", "8.8.8.8"); resp.StatusCode != 403 {
		t.Error("let 8.8.8.8 in")
	}
	cfg := decode[map[string]any](t, e.do("GET", "/api/config", nil, "X-Forwarded-For", "192.168.1.1"))
	if cfg["can_create"] != false {
		t.Errorf("can_create from 192.168.1.1: %v", cfg["can_create"])
	}
	cfg = decode[map[string]any](t, e.do("GET", "/api/config", nil, "X-Forwarded-For", "1.2.3.4, 10.9.9.9"))
	if cfg["can_create"] != true {
		t.Errorf("can_create from 10.9.9.9: %v", cfg["can_create"])
	}
	fields := map[string]string{"expires": "3600", "views": "1", "access": seal.EncodeKey(seal.NewSeed())}
	blobs := map[string][][]byte{"manifest": {make([]byte, 64)}}
	if resp := e.form(fields, blobs, "X-Forwarded-For", "192.168.1.1"); resp.StatusCode != 403 {
		t.Errorf("created from 192.168.1.1: %d", resp.StatusCode)
	}
	if resp := e.form(fields, blobs, "X-Forwarded-For", "10.0.0.1"); resp.StatusCode != 201 {
		t.Errorf("create from 10.0.0.1: %d", resp.StatusCode)
	}
}

func TestRateLimit(t *testing.T) {
	e := setup(t, func(c *config.Config) { c.CreateLimit = 2 })
	fields := map[string]string{"expires": "3600", "views": "1", "access": seal.EncodeKey(seal.NewSeed())}
	blobs := map[string][][]byte{"manifest": {make([]byte, 64)}}
	for i := range 2 {
		if resp := e.form(fields, blobs); resp.StatusCode != 201 {
			t.Fatalf("create %d: %d", i, resp.StatusCode)
		}
	}
	resp := e.form(fields, blobs)
	if resp.StatusCode != 429 || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("third create: %d", resp.StatusCode)
	}
}

func TestServerDefaults(t *testing.T) {
	e := setup(t, func(c *config.Config) {
		c.DefaultTTL = 8 * time.Hour
		c.DefaultViews = 3
		c.DefaultPassword = true
		c.DefaultHideText = false
	})
	d, err := e.c.Defaults(context.Background())
	if err != nil || d.TTL != 8*time.Hour || d.Views != 3 || d.HideText {
		t.Fatalf("defaults %+v %v", d, err)
	}
	// Without an expiry or views, a secret gets the server's.
	sent, err := e.c.Send(context.Background(), client.SendOptions{Text: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if left := time.Until(sent.ExpiresAt); sent.MaxViews != 3 || left < 8*time.Hour-time.Minute || left > 8*time.Hour {
		t.Fatalf("got %d views, %s", sent.MaxViews, left)
	}
	// Given, they are the sender's.
	sent = e.send(client.SendOptions{Text: "x", Views: 2, Expires: 5 * time.Minute})
	if left := time.Until(sent.ExpiresAt); sent.MaxViews != 2 || left > 5*time.Minute {
		t.Fatalf("got %d views, %s", sent.MaxViews, left)
	}
}

func TestConfig(t *testing.T) {
	e := setup(t)
	cfg := decode[map[string]any](t, e.do("GET", "/api/config", nil))
	want := map[string]any{
		"app_name": "Test", "version": "test", "max_ttl": float64(7 * 86400), "default_ttl": float64(3600), "max_views": float64(100),
		"max_text_size": float64(64 << 10), "max_file_size": float64(1 << 20), "max_files": float64(3), "max_attempts": float64(3),
		"view_log": true, "can_create": true, "download_url": "",
		"default_views": float64(1), "default_password": false, "default_hide_text": true,
	}
	for k, v := range want {
		if cfg[k] != v {
			t.Errorf("%s = %v, want %v", k, cfg[k], v)
		}
	}
}

func TestUI(t *testing.T) {
	// The pages carry APP_NAME from the start, for link previews.
	e := setup(t, func(c *config.Config) { c.AppName = "Send <&>" })
	for _, p := range []string{"/", "/security", "/cli", "/s/AAAAAAAAAAAAAAAAAAAAAA", "/s/anything"} {
		resp := e.do("GET", p, nil)
		body, _ := io.ReadAll(resp.Body)
		h := resp.Header
		if resp.StatusCode != 200 || !strings.Contains(string(body), "<title>Send &lt;&amp;&gt;</title>") {
			t.Fatalf("%s: %d %s", p, resp.StatusCode, body)
		}
		csp := h.Get("Content-Security-Policy")
		if !strings.Contains(csp, "connect-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") || !strings.Contains(csp, "script-src 'self';") {
			t.Errorf("%s: CSP %q", p, csp)
		}
		for k, v := range map[string]string{
			"Cache-Control": "no-store", "Referrer-Policy": "no-referrer", "X-Frame-Options": "DENY",
			"X-Content-Type-Options": "nosniff", "X-Robots-Tag": "noindex, nofollow, noarchive",
		} {
			if h.Get(k) != v {
				t.Errorf("%s: %s = %q, want %q", p, k, h.Get(k), v)
			}
		}
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(e.srv.URL + "/security/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 301 || resp.Header.Get("Location") != "/security" {
		t.Errorf("/security/: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	for _, p := range []string{"/nope", "/s/", "/s/a/b", "/api/nope"} {
		if resp := e.do("GET", p, nil); resp.StatusCode != 404 {
			t.Errorf("%s: %d", p, resp.StatusCode)
		}
	}
	resp = e.do("GET", "/assets/app.js", nil, "Accept-Encoding", "gzip")
	if resp.Header.Get("Content-Encoding") != "gzip" || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("asset headers %v", resp.Header)
	}
}

func TestBadIDs(t *testing.T) {
	e := setup(t)
	access := seal.EncodeKey(seal.NewSeed())
	for _, id := range []string{"short", "AAAAAAAAAAAAAAAAAAAAAB", "AAAAAAAAAAAAAAAAAAAA*A"} {
		if resp := e.do("GET", "/api/secrets/"+id, nil, "X-Access-Key", access); resp.StatusCode != 404 {
			t.Errorf("GET %s: %d", id, resp.StatusCode)
		}
		body := strings.NewReader(`{"access":"` + access + `"}`)
		if resp := e.do("POST", "/api/secrets/"+id+"/open", body, "Content-Type", "application/json"); resp.StatusCode != 404 {
			t.Errorf("open %s: %d", id, resp.StatusCode)
		}
	}
	if resp := e.do("POST", "/api/secrets/AAAAAAAAAAAAAAAAAAAAAA/open", strings.NewReader(`{"access":"x","extra":1}`), "Content-Type", "application/json"); resp.StatusCode != 400 {
		t.Errorf("unknown JSON field: %d", resp.StatusCode)
	}
}

func TestHealth(t *testing.T) {
	e := setup(t)
	if resp := e.do("GET", "/healthz", nil); resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	e.mr.Close()
	if resp := e.do("GET", "/healthz", nil); resp.StatusCode != 503 {
		t.Fatal(resp.StatusCode)
	}
}
