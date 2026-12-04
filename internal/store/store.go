// Package store keeps secrets in Redis. It only ever holds ciphertext and
// hashes of keys: what decrypts a secret stays in its link.
//
// A secret is a hash and, once viewed, a list. They share a hash tag (so they
// live in the same Redis Cluster slot) and the secret's expiry:
//
//	paste:{id}        HASH  its state, the hashes of its keys and, while it
//	                        can be viewed, its blobs: m (the manifest) and
//	                        f0, f1… (the files)
//	paste:{id}:views  LIST  when it was viewed and, unless the view log is
//	                        off, from where; newest first
//
// When its last view is used, its creator or a recipient deletes it, or too
// many wrong passwords are tried, the blobs go at once and the rest stays until the
// secret would have expired, so the link tells what happened rather than
// "not found".
package store

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// States of a secret.
const (
	Active  = "active"  // can be viewed
	Burned  = "burned"  // its last view was used
	Deleted = "deleted" // its creator deleted it
	Locked  = "locked"  // destroyed after too many wrong passwords
)

// logCap bounds the views kept for the creator.
const logCap = 100

var (
	ErrNotFound         = errors.New("not found")
	ErrPasswordRequired = errors.New("password required")
	ErrFull             = errors.New("storage is full")
)

// WrongPasswordError refuses a wrong password. Left is how many more may be
// tried before the secret is destroyed, or -1 without a limit.
type WrongPasswordError struct{ Left int }

func (e *WrongPasswordError) Error() string { return "wrong password" }

// EndedError refuses a secret that can no longer be viewed.
type EndedError struct{ Status string }

func (e *EndedError) Error() string { return "secret " + e.Status }

func secretKey(id string) string { return "paste:{" + id + "}" }
func viewsKey(id string) string  { return "paste:{" + id + "}:views" }

// NewSecret is what creating a secret takes. The hashes are hex SHA-256.
type NewSecret struct {
	Manifest     []byte
	Files        [][]byte
	TTL          time.Duration
	MaxViews     int
	AccessHash   string // of the access key, which comes from the link
	PasswordHash string // of the password proof; "" = no password
	ManageHash   string // of the creator's manage key
}

// Secret describes a secret, without its blobs.
type Secret struct {
	ID        string
	Status    string
	CreatedAt time.Time
	ExpiresAt time.Time
	EndedAt   *time.Time // when it stopped being viewable
	MaxViews  int
	Views     int
	Password  bool
	Files     int
	Size      int64  // bytes of ciphertext, files included
	Failures  int    // wrong passwords tried
	DeletedBy string // "creator" or "recipient", once deleted

	AccessHash string
	ManageHash string
}

// View is one opening of a secret.
type View struct {
	At        time.Time `json:"at"`
	IP        string    `json:"ip,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
}

// Opened is what a view of a secret gets.
type Opened struct {
	Manifest []byte
	Files    [][]byte
	Views    int  // views so far, this one included
	MaxViews int  //
	Burned   bool // this was the last view: the secret is gone
}

type Store struct {
	rdb *redis.Client
}

func New(rdb *redis.Client) *Store { return &Store{rdb: rdb} }

func (s *Store) Ping(ctx context.Context) error { return s.rdb.Ping(ctx).Err() }

// NewID returns a random ID of 128 bits, 22 characters long.
func NewID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// ValidID tells whether s could be an ID made by NewID.
func ValidID(s string) bool {
	if len(s) != 22 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	// The last character holds 2 bits of the 16 bytes and 4 of padding.
	return strings.IndexByte("AQgw", s[21]) >= 0
}

// Create stores a new secret and returns its ID and expiry.
func (s *Store) Create(ctx context.Context, n NewSecret) (string, time.Time, error) {
	id := NewID()
	now := time.Now()
	expires := now.Add(n.TTL).Truncate(time.Millisecond)
	size := int64(len(n.Manifest))
	for _, f := range n.Files {
		size += int64(len(f))
	}
	fields := []any{
		"status", Active,
		"created", now.UnixMilli(),
		"expires", expires.UnixMilli(),
		"max_views", n.MaxViews,
		"views", 0,
		"failures", 0,
		"access", n.AccessHash,
		"password", n.PasswordHash,
		"manage", n.ManageHash,
		"files", len(n.Files),
		"size", size,
		"m", n.Manifest,
	}
	for i, f := range n.Files {
		fields = append(fields, "f"+strconv.Itoa(i), f)
	}
	key := secretKey(id)
	var hset *redis.IntCmd
	_, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		hset = p.HSet(ctx, key, fields...)
		p.PExpireAt(ctx, key, expires)
		return nil
	})
	if err != nil {
		// A full Redis refuses the HSET as it is queued, and the EXEC then
		// fails with EXECABORT: the reason is on the HSET.
		if isOOM(err) || hset != nil && isOOM(hset.Err()) {
			return "", time.Time{}, ErrFull
		}
		return "", time.Time{}, err
	}
	return id, expires, nil
}

func isOOM(err error) bool { return err != nil && strings.HasPrefix(err.Error(), "OOM ") }

var metaFields = []string{
	"status", "created", "expires", "ended", "max_views", "views",
	"password", "files", "size", "failures", "access", "manage", "deleted_by",
}

// Get describes a secret, whatever its state, until it expires.
func (s *Store) Get(ctx context.Context, id string) (*Secret, error) {
	vals, err := s.rdb.HMGet(ctx, secretKey(id), metaFields...).Result()
	if err != nil {
		return nil, err
	}
	str := func(i int) string {
		v, _ := vals[i].(string)
		return v
	}
	num := func(i int) int64 {
		n, _ := strconv.ParseInt(str(i), 10, 64)
		return n
	}
	if str(0) == "" {
		return nil, ErrNotFound
	}
	sec := &Secret{
		ID:         id,
		Status:     str(0),
		CreatedAt:  time.UnixMilli(num(1)).UTC(),
		ExpiresAt:  time.UnixMilli(num(2)).UTC(),
		MaxViews:   int(num(4)),
		Views:      int(num(5)),
		Password:   str(6) != "",
		Files:      int(num(7)),
		Size:       num(8),
		Failures:   int(num(9)),
		AccessHash: str(10),
		ManageHash: str(11),
		DeletedBy:  str(12),
	}
	if ms := num(3); ms > 0 {
		t := time.UnixMilli(ms).UTC()
		sec.EndedAt = &t
	}
	return sec, nil
}

// Views lists the views of a secret, newest first.
func (s *Store) Views(ctx context.Context, id string) ([]View, error) {
	raw, err := s.rdb.LRange(ctx, viewsKey(id), 0, -1).Result()
	if err != nil {
		return nil, err
	}
	out := make([]View, 0, len(raw))
	for _, r := range raw {
		var v View
		if json.Unmarshal([]byte(r), &v) == nil {
			out = append(out, v)
		}
	}
	return out, nil
}

// wipeLua defines wipe(files, status, now), which deletes the blobs of the
// secret in KEYS[1] (with `files` of them) and records why and when it ended.
const wipeLua = `
local function wipe(files, status, now)
  redis.call('HDEL', KEYS[1], 'm')
  for i = 0, tonumber(files) - 1 do redis.call('HDEL', KEYS[1], 'f' .. i) end
  redis.call('HSET', KEYS[1], 'status', status, 'ended', now)
end
`

// authorizeLua defines authorize(now, maxAttempts), the check of what opens
// the secret KEYS[1]: ARGV[1] must match its access hash and ARGV[2] its
// password hash, if it has one. A wrong password is counted, and at
// maxAttempts of them (0 = no limit) the secret is destroyed. It returns the
// secret's {status, access, password, max_views, files, expires}, or nil and
// the reply that refuses.
const authorizeLua = wipeLua + `
local function authorize(now, maxAttempts)
  local s = redis.call('HMGET', KEYS[1], 'status', 'access', 'password', 'max_views', 'files', 'expires')
  if not s[1] or s[2] ~= ARGV[1] then return nil, {'missing'} end
  if s[1] ~= 'active' then return nil, {s[1]} end
  if s[3] and s[3] ~= '' then
    if ARGV[2] == '' then return nil, {'password'} end
    if ARGV[2] ~= s[3] then
      local failures = redis.call('HINCRBY', KEYS[1], 'failures', 1)
      local max = tonumber(maxAttempts)
      if max > 0 and failures >= max then
        wipe(s[5], 'locked', now)
        return nil, {'locked'}
      end
      if max > 0 then return nil, {'denied', tostring(max - failures)} end
      return nil, {'denied', '-1'}
    end
  end
  return s
end
`

// refusal turns what authorize refused with into an error.
func refusal(res []string) error {
	switch res[0] {
	case "missing":
		return ErrNotFound
	case "password":
		return ErrPasswordRequired
	case "denied":
		left := -1
		if len(res) > 1 {
			left, _ = strconv.Atoi(res[1])
		}
		return &WrongPasswordError{Left: left}
	default:
		return &EndedError{Status: res[0]}
	}
}

// openScript hands out a secret's blobs and counts the view, when authorize
// (ARGV[3] = now, ARGV[5] = max attempts) lets the caller in. The view
// (ARGV[4], JSON) goes in the log KEYS[2], which keeps ARGV[6] of them.
// Returns {'ok', views, max_views, burned, manifest, files...}.
var openScript = redis.NewScript(authorizeLua + `
local s, refused = authorize(ARGV[3], ARGV[5])
if not s then return refused end
local views = redis.call('HINCRBY', KEYS[1], 'views', 1)
redis.call('LPUSH', KEYS[2], ARGV[4])
redis.call('LTRIM', KEYS[2], 0, tonumber(ARGV[6]) - 1)
redis.call('PEXPIREAT', KEYS[2], s[6])
local fields = {'m'}
for i = 0, tonumber(s[5]) - 1 do fields[#fields + 1] = 'f' .. i end
local blobs = redis.call('HMGET', KEYS[1], unpack(fields))
local burned = '0'
if views >= tonumber(s[4]) then
  burned = '1'
  wipe(s[5], 'burned', ARGV[3])
end
local out = {'ok', tostring(views), s[4], burned}
for _, b in ipairs(blobs) do out[#out + 1] = b end
return out
`)

// Open views a secret: accessHash and passwordHash ("" when none was given)
// are hex SHA-256 of the proofs the viewer sent. maxAttempts is how many wrong
// passwords destroy it (0 = no limit).
func (s *Store) Open(ctx context.Context, id, accessHash, passwordHash string, view View, maxAttempts int) (*Opened, error) {
	entry, _ := json.Marshal(view)
	res, err := openScript.Run(ctx, s.rdb, []string{secretKey(id), viewsKey(id)},
		accessHash, passwordHash, time.Now().UnixMilli(), entry, maxAttempts, logCap).StringSlice()
	if err != nil {
		return nil, err
	}
	if res[0] != "ok" {
		return nil, refusal(res)
	}
	views, _ := strconv.Atoi(res[1])
	maxViews, _ := strconv.Atoi(res[2])
	o := &Opened{Views: views, MaxViews: maxViews, Burned: res[3] == "1", Manifest: []byte(res[4])}
	for _, f := range res[5:] {
		o.Files = append(o.Files, []byte(f))
	}
	return o, nil
}

// burnScript deletes the secret KEYS[1] for whoever may open it: the same
// check as openScript (ARGV[1] access, ARGV[2] password, ARGV[3] now, ARGV[4]
// max attempts), so deleting is no way around counting wrong passwords.
var burnScript = redis.NewScript(authorizeLua + `
local s, refused = authorize(ARGV[3], ARGV[4])
if not s then return refused end
wipe(s[5], 'deleted', ARGV[3])
redis.call('HSET', KEYS[1], 'deleted_by', 'recipient')
return {'ok'}
`)

// Burn destroys a secret for a recipient, who shows the same proofs as to
// open it, rather than wait for it to expire.
func (s *Store) Burn(ctx context.Context, id, accessHash, passwordHash string, maxAttempts int) error {
	res, err := burnScript.Run(ctx, s.rdb, []string{secretKey(id)},
		accessHash, passwordHash, time.Now().UnixMilli(), maxAttempts).StringSlice()
	if err != nil {
		return err
	}
	if res[0] != "ok" {
		return refusal(res)
	}
	return nil
}

// deleteScript deletes the blobs of the secret KEYS[1] when ARGV[1] matches
// its manage hash, and returns its state from before.
var deleteScript = redis.NewScript(wipeLua + `
local s = redis.call('HMGET', KEYS[1], 'status', 'manage', 'files')
if not s[1] or s[2] ~= ARGV[1] then return 'missing' end
if s[1] ~= 'active' then return s[1] end
wipe(s[3], 'deleted', ARGV[2])
redis.call('HSET', KEYS[1], 'deleted_by', 'creator')
return 'active'
`)

// Delete destroys a secret for its creator, whose manage key hashes to
// manageHash. An ended secret gives an EndedError.
func (s *Store) Delete(ctx context.Context, id, manageHash string) error {
	st, err := deleteScript.Run(ctx, s.rdb, []string{secretKey(id)}, manageHash, time.Now().UnixMilli()).Text()
	if err != nil {
		return err
	}
	switch st {
	case Active:
		return nil
	case "missing":
		return ErrNotFound
	default:
		return &EndedError{Status: st}
	}
}

// Allow is a fixed-window rate limiter: at most limit calls per minute for
// each key in a bucket. limit <= 0 allows everything. When it refuses, it
// says how long until the window resets.
func (s *Store) Allow(ctx context.Context, bucket, key string, limit int) (bool, time.Duration, error) {
	if limit <= 0 {
		return true, 0, nil
	}
	now := time.Now()
	n := now.Unix() / 60
	k := fmt.Sprintf("paste:rl:%s:%s:%d", bucket, key, n)
	var incr *redis.IntCmd
	_, err := s.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		incr = p.Incr(ctx, k)
		p.Expire(ctx, k, 61*time.Second)
		return nil
	})
	if err != nil {
		return false, 0, err
	}
	if incr.Val() > int64(limit) {
		return false, time.Unix((n+1)*60, 0).Sub(now), nil
	}
	return true, 0, nil
}
