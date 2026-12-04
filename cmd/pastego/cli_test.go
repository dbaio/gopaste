package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"report.pdf":          "report.pdf",
		"../../etc/passwd":    "passwd",
		`..\..\Windows\x.dll`: "x.dll",
		"/abs/path.txt":       "path.txt",
		".bashrc":             "bashrc",
		"..":                  "file-3",
		"":                    "file-3",
		"a\x00b\nc.txt":       "abc.txt",
		"C:evil":              "Cevil",
	} {
		if got := safeName(in, 2); got != want {
			t.Errorf("safeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSaveDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	for i, want := range []string{"a.txt", "a (2).txt", "a (3).txt"} {
		path, err := save(dir, "a.txt", []byte{byte(i)})
		if err != nil || path != filepath.Join(dir, want) {
			t.Fatalf("save %d = %s, %v", i, path, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); len(b) != 1 || b[0] != 0 {
		t.Fatal("a.txt was overwritten")
	}
	if fi, _ := os.Stat(filepath.Join(dir, "a.txt")); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %s", fi.Mode())
	}
}
