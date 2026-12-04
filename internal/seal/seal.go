// Package seal is pastego's encryption, the same the browser does
// (web/src/lib/crypto.ts). The command-line client and the tests use it; the
// server never does: it only ever holds what Seal produces.
//
// A link carries a random 32-byte seed after the "#", which browsers never
// send to the server. From it, and from the password when there is one, come:
//
//	pw     = PBKDF2-HMAC-SHA256(NFC(password), salt = seed, 600 000 rounds, 32 bytes)
//	key    = HKDF-SHA256(seed || pw, info "pastego/v1 encryption")  the AES-256-GCM key
//	access = HKDF-SHA256(seed, info "pastego/v1 access")            shows the server the link
//	proof  = HKDF-SHA256(pw, info "pastego/v1 password")            shows the server the password
//
// (seed alone where there is no password.) The server keeps SHA-256 hashes of
// access and proof, and asks for them before it hands out the ciphertext, so
// the ID in a URL is not enough to open, burn or even look up a secret.
//
// Each blob is a random 12-byte nonce, then the AES-GCM ciphertext and tag,
// sealed with its role as additional data, so blobs can't be swapped around.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

const (
	SeedSize   = 32
	ProofSize  = 32 // access keys and password proofs
	Iterations = 600_000
	NonceSize  = 12
	Overhead   = NonceSize + 16 // what sealing adds to a plaintext
	Version    = 1

	ManifestAAD = "pastego/v1 manifest"
	padding     = 256 // manifests are padded to a multiple of this
)

// iterations is Iterations, unless a test lowered it (FastKeysForTesting).
var iterations = Iterations

// FastKeysForTesting makes Derive cheap, and its keys useless with real
// links: for the tests of packages that derive many keys. Call it before any.
func FastKeysForTesting() { iterations = 1000 }

// FileAAD is the additional data of the i-th attached file.
func FileAAD(i int) string { return "pastego/v1 file " + strconv.Itoa(i) }

var ErrDecrypt = errors.New("seal: the secret could not be decrypted")

// Keys are what a seed and a password give.
type Keys struct {
	Access   []byte // shows the server the link
	Password []byte // shows the server the password; nil without one
	aead     cipher.AEAD
}

// NewSeed returns a random seed, the secret part of a link.
func NewSeed() []byte {
	b := make([]byte, SeedSize)
	_, _ = rand.Read(b) // never fails
	return b
}

// Derive computes the keys of a seed and password ("" for none).
func Derive(seed []byte, password string) (*Keys, error) {
	if len(seed) != SeedSize {
		return nil, fmt.Errorf("seal: a seed has %d bytes, not %d", SeedSize, len(seed))
	}
	access, err := AccessKey(seed)
	if err != nil {
		return nil, err
	}
	ikm, proof := seed, []byte(nil)
	if password != "" {
		pw, err := pbkdf2.Key(sha256.New, norm.NFC.String(password), seed, iterations, 32)
		if err != nil {
			return nil, err
		}
		ikm = append(slices.Clone(seed), pw...)
		if proof, err = hkdf.Key(sha256.New, pw, nil, "pastego/v1 password", ProofSize); err != nil {
			return nil, err
		}
	}
	key, err := hkdf.Key(sha256.New, ikm, nil, "pastego/v1 encryption", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Keys{Access: access, Password: proof, aead: aead}, nil
}

// AccessKey is Derive's Access alone, without the cost of a password.
func AccessKey(seed []byte) ([]byte, error) {
	return hkdf.Key(sha256.New, seed, nil, "pastego/v1 access", ProofSize)
}

// Seal encrypts plain for the role aad (ManifestAAD or FileAAD).
func (k *Keys) Seal(plain []byte, aad string) []byte {
	nonce := make([]byte, NonceSize)
	_, _ = rand.Read(nonce)
	return k.sealWith(nonce, plain, aad)
}

func (k *Keys) sealWith(nonce, plain []byte, aad string) []byte {
	out := make([]byte, 0, len(plain)+Overhead)
	out = append(out, nonce...)
	return k.aead.Seal(out, nonce, plain, []byte(aad))
}

// Open decrypts a blob made by Seal for the same role.
func (k *Keys) Open(blob []byte, aad string) ([]byte, error) {
	if len(blob) < Overhead {
		return nil, ErrDecrypt
	}
	plain, err := k.aead.Open(nil, blob[:NonceSize], blob[NonceSize:], []byte(aad))
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}

// Manifest is the first blob of a secret: its text and what describes its
// files, which follow it in the same order.
type Manifest struct {
	Version int    `json:"v"`
	Text    string `json:"text"`
	Files   []File `json:"files,omitempty"`
	Mask    bool   `json:"mask,omitempty"` // hide the text until the recipient asks to see it
}

type File struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
	Size int64  `json:"size"`
}

// Encode returns the manifest as JSON padded with spaces to a multiple of 256
// bytes, so the size of a short secret (a password) does not show.
func (m Manifest) Encode() []byte {
	m.Version = Version
	raw, _ := json.Marshal(m)
	n := max(1, (len(raw)+padding-1)/padding) * padding
	out := make([]byte, n)
	copy(out, raw)
	for i := len(raw); i < n; i++ {
		out[i] = ' '
	}
	return out
}

func DecodeManifest(b []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("seal: bad manifest: %w", err)
	}
	if m.Version != Version {
		return m, fmt.Errorf("seal: manifest version %d is not supported", m.Version)
	}
	return m, nil
}

// EncodeKey writes a seed or a proof for a link or a request.
func EncodeKey(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// DecodeKey reads what EncodeKey wrote, of exactly size bytes.
func DecodeKey(s string, size int) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(b) != size {
		return nil, errors.New("seal: malformed key")
	}
	return b, nil
}

// ParseLink splits https://host/s/<id>#<seed> into the server's address, the
// secret's ID and its seed (nil when the link has no "#" part).
func ParseLink(link string) (base, id string, seed []byte, err error) {
	rest, frag, hasFrag := strings.Cut(strings.TrimSpace(link), "#")
	base, id, ok := strings.Cut(rest, "/s/")
	if !ok || base == "" || id == "" || strings.ContainsAny(id, "/?") {
		return "", "", nil, errors.New("not a link to a secret (https://…/s/<id>#<key>)")
	}
	if hasFrag {
		if seed, err = DecodeKey(frag, SeedSize); err != nil {
			return "", "", nil, errors.New("the key after # in the link is damaged: copy the whole link")
		}
	}
	return base, id, seed, nil
}
