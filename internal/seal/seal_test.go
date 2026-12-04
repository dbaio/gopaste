package seal

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"
)

// The vectors are shared with web/scripts/crypto.test.ts, which checks that
// the browser derives and seals exactly the same: regenerate them with
// go test ./internal/seal -update.
var update = flag.Bool("update", false, "rewrite testdata/vectors.json")

type vector struct {
	Name      string `json:"name"`
	Seed      string `json:"seed"`
	Password  string `json:"password"`
	Access    string `json:"access"`
	Proof     string `json:"password_proof,omitempty"`
	Nonce     string `json:"nonce"`
	AAD       string `json:"aad"`
	Plaintext string `json:"plaintext"`
	Blob      string `json:"blob"`
}

type vectorFile struct {
	Iterations int      `json:"iterations"`
	Vectors    []vector `json:"vectors"`
}

func seq(n int, start byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = start + byte(i)
	}
	return b
}

func makeVectors(t *testing.T) vectorFile {
	t.Helper()
	cases := []struct {
		name, password string
		aad            string
		plain          []byte
	}{
		{"no password", "", ManifestAAD, Manifest{Text: "hunter2"}.Encode()},
		{"password", "correct horse ⚡ açaí", ManifestAAD, Manifest{Text: "db: postgres://app:s3cr3t@db/app", Files: []File{{Name: "id_ed25519", Size: 3}}, Mask: true}.Encode()},
		{"decomposed password", "correct horse ⚡ ac\u0327ai\u0301", FileAAD(0), []byte{0, 1, 2}},
	}
	var out vectorFile
	out.Iterations = Iterations
	for i, c := range cases {
		seed := seq(SeedSize, byte(i*40))
		nonce := seq(NonceSize, byte(200+i))
		k, err := Derive(seed, c.password)
		if err != nil {
			t.Fatal(err)
		}
		v := vector{
			Name: c.name, Seed: EncodeKey(seed), Password: c.password, Access: EncodeKey(k.Access),
			Nonce: EncodeKey(nonce), AAD: c.aad, Plaintext: EncodeKey(c.plain), Blob: EncodeKey(k.sealWith(nonce, c.plain, c.aad)),
		}
		if k.Password != nil {
			v.Proof = EncodeKey(k.Password)
		}
		out.Vectors = append(out.Vectors, v)
	}
	return out
}

func TestVectors(t *testing.T) {
	got := makeVectors(t)
	if *update {
		b, _ := json.MarshalIndent(got, "", "  ")
		if err := os.WriteFile("testdata/vectors.json", append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var want vectorFile
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	if got.Iterations != want.Iterations || len(got.Vectors) != len(want.Vectors) {
		t.Fatalf("vectors changed: run go test ./internal/seal -update")
	}
	for i := range want.Vectors {
		if got.Vectors[i] != want.Vectors[i] {
			t.Errorf("vector %q:\n got %+v\nwant %+v", want.Vectors[i].Name, got.Vectors[i], want.Vectors[i])
		}
	}
}

func TestNormalisedPassword(t *testing.T) {
	seed := NewSeed()
	a, _ := Derive(seed, "açaí")
	b, _ := Derive(seed, "ac\u0327ai\u0301")
	if !bytes.Equal(a.Password, b.Password) {
		t.Fatal("composed and decomposed spellings differ")
	}
	blob := a.Seal([]byte("x"), ManifestAAD)
	if _, err := b.Open(blob, ManifestAAD); err != nil {
		t.Fatal(err)
	}
}

func TestRoundTrip(t *testing.T) {
	seed := NewSeed()
	k, err := Derive(seed, "pw")
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte("the eagle has landed")
	blob := k.Seal(plain, FileAAD(1))
	if len(blob) != len(plain)+Overhead {
		t.Fatalf("blob is %d bytes, want %d", len(blob), len(plain)+Overhead)
	}
	if bytes.Contains(blob, plain) {
		t.Fatal("plaintext in the blob")
	}
	got, err := k.Open(blob, FileAAD(1))
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("Open = %q, %v", got, err)
	}

	// Another role, password, seed or a flipped bit: nothing comes out.
	if _, err := k.Open(blob, FileAAD(0)); err != ErrDecrypt {
		t.Error("opened as another file")
	}
	if _, err := k.Open(blob, ManifestAAD); err != ErrDecrypt {
		t.Error("opened as the manifest")
	}
	other, _ := Derive(seed, "pW")
	if _, err := other.Open(blob, FileAAD(1)); err != ErrDecrypt {
		t.Error("opened with another password")
	}
	none, _ := Derive(seed, "")
	if _, err := none.Open(blob, FileAAD(1)); err != ErrDecrypt {
		t.Error("opened without the password")
	}
	if none.Password != nil || bytes.Equal(none.Access, nil) || !bytes.Equal(none.Access, k.Access) {
		t.Error("the access key must depend on the seed alone")
	}
	blob[len(blob)-1] ^= 1
	if _, err := k.Open(blob, FileAAD(1)); err != ErrDecrypt {
		t.Error("opened a tampered blob")
	}
	if _, err := k.Open(blob[:Overhead-1], FileAAD(1)); err != ErrDecrypt {
		t.Error("opened a truncated blob")
	}
}

func TestManifest(t *testing.T) {
	for _, text := range []string{"", "x", strings.Repeat("y", 300)} {
		m := Manifest{Text: text, Files: []File{{Name: "a.txt", Type: "text/plain", Size: 2}}}
		b := m.Encode()
		if len(b)%256 != 0 || len(b) == 0 {
			t.Fatalf("encoded to %d bytes", len(b))
		}
		got, err := DecodeManifest(b)
		if err != nil {
			t.Fatal(err)
		}
		if got.Version != Version || got.Text != text || len(got.Files) != 1 || got.Files[0] != m.Files[0] {
			t.Fatalf("got %+v", got)
		}
	}
	if _, err := DecodeManifest([]byte(`{"v":2,"text":"x"}`)); err == nil {
		t.Error("accepted another version")
	}
}

func TestParseLink(t *testing.T) {
	seed := NewSeed()
	base, id, got, err := ParseLink(" https://paste.example.com/s/AbCdEfGhIjKlMnOpQrStUw#" + EncodeKey(seed) + "\n")
	if err != nil || base != "https://paste.example.com" || id != "AbCdEfGhIjKlMnOpQrStUw" || !bytes.Equal(got, seed) {
		t.Fatalf("ParseLink = %q %q %x %v", base, id, got, err)
	}
	if _, _, got, err := ParseLink("http://localhost:8080/s/abc"); err != nil || got != nil {
		t.Fatalf("without a key: %x %v", got, err)
	}
	for _, bad := range []string{"", "https://x/abc", "https://x/s/", "/s/abc#" + EncodeKey(seed), "https://x/s/abc#short", "https://x/s/a/b#" + EncodeKey(seed)} {
		if _, _, _, err := ParseLink(bad); err == nil {
			t.Errorf("ParseLink(%q) succeeded", bad)
		}
	}
}

func TestDecodeKey(t *testing.T) {
	k := seq(32, 1)
	if got, err := DecodeKey(EncodeKey(k), 32); err != nil || !bytes.Equal(got, k) {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"", EncodeKey(k[:31]), EncodeKey(k) + "A", strings.Replace(EncodeKey(k), "A", "+", 1) + "=", "!" + EncodeKey(k)[1:]} {
		if _, err := DecodeKey(bad, 32); err == nil {
			t.Errorf("DecodeKey(%q) succeeded", bad)
		}
	}
}
