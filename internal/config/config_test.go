package config

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != ":8080" || c.AppName != "pastego" || c.MaxTTL != 7*24*time.Hour || c.DefaultTTL != time.Hour ||
		c.MaxViews != 100 || c.MaxTextSize != 512<<10 || c.MaxFileSize != 1<<20 || c.MaxFiles != 3 || c.MaxAttempts != 5 ||
		!c.ViewLog || c.RateLimit != 300 || c.CreateLimit != 30 || c.ProxyHops != 0 || c.AllowedNetworks != nil || c.CreateNetworks != nil ||
		c.DownloadURL != DefaultDownloadURL || c.DefaultViews != 1 || c.DefaultPassword || !c.DefaultHideText {
		t.Fatalf("defaults: %+v", c)
	}
}

func TestParse(t *testing.T) {
	t.Setenv("PUBLIC_URL", "https://paste.example.com/")
	t.Setenv("MAX_TTL", "30d")
	t.Setenv("DEFAULT_TTL", "15m")
	t.Setenv("DEFAULT_VIEWS", "3")
	t.Setenv("DEFAULT_PASSWORD", "on")
	t.Setenv("DEFAULT_HIDE_TEXT", "off")
	t.Setenv("MAX_TEXT_SIZE", "1MB")
	t.Setenv("MAX_FILE_SIZE", "512 kb")
	t.Setenv("MAX_FILES", "0")
	t.Setenv("VIEW_LOG", "off")
	t.Setenv("TRUST_PROXY", "true")
	t.Setenv("ALLOWED_NETWORKS", "10.0.0.0/8, 192.168.1.20 fd00::/8,::ffff:172.16.0.0/108")
	t.Setenv("CREATE_NETWORKS", "10.1.2.3/16")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.168.1.20/32"),
		netip.MustParsePrefix("fd00::/8"), netip.MustParsePrefix("172.16.0.0/12"),
	}
	if c.PublicURL != "https://paste.example.com" || c.MaxTTL != 30*24*time.Hour || c.DefaultTTL != 15*time.Minute ||
		c.MaxTextSize != 1<<20 || c.MaxFileSize != 512<<10 || c.MaxFiles != 0 || c.ViewLog || c.ProxyHops != 1 ||
		len(c.AllowedNetworks) != len(want) || c.CreateNetworks[0] != netip.MustParsePrefix("10.1.0.0/16") ||
		c.DefaultViews != 3 || !c.DefaultPassword || c.DefaultHideText {
		t.Fatalf("%+v", c)
	}
	for i := range want {
		if c.AllowedNetworks[i] != want[i] {
			t.Errorf("network %d = %s, want %s", i, c.AllowedNetworks[i], want[i])
		}
	}
}

func TestInvalid(t *testing.T) {
	for _, c := range []struct{ key, value, msg string }{
		{"MAX_TTL", "30s", "MAX_TTL"},
		{"MAX_TTL", "soon", "MAX_TTL"},
		{"DEFAULT_TTL", "8d", "DEFAULT_TTL"},
		{"MAX_VIEWS", "0", "MAX_VIEWS"},
		{"DEFAULT_VIEWS", "0", "DEFAULT_VIEWS"},
		{"DEFAULT_VIEWS", "101", "DEFAULT_VIEWS"},
		{"DEFAULT_PASSWORD", "sometimes", "DEFAULT_PASSWORD"},
		{"DEFAULT_HIDE_TEXT", "maybe", "DEFAULT_HIDE_TEXT"},
		{"MAX_TEXT_SIZE", "lots", "MAX_TEXT_SIZE"},
		{"MAX_FILES", "-1", "MAX_FILES"},
		{"MAX_PASSWORD_ATTEMPTS", "-1", "MAX_PASSWORD_ATTEMPTS"},
		{"VIEW_LOG", "maybe", "VIEW_LOG"},
		{"TRUST_PROXY", "nginx", "TRUST_PROXY"},
		{"ALLOWED_NETWORKS", "10.0.0.0/33", "ALLOWED_NETWORKS"},
		{"CREATE_NETWORKS", "intranet", "CREATE_NETWORKS"},
	} {
		t.Run(c.key+"="+c.value, func(t *testing.T) {
			t.Setenv(c.key, c.value)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), c.msg) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestParseDuration(t *testing.T) {
	for in, want := range map[string]time.Duration{"5m": 5 * time.Minute, "1h30m": 90 * time.Minute, "2d": 48 * time.Hour} {
		if got, err := ParseDuration(in); err != nil || got != want {
			t.Errorf("ParseDuration(%q) = %s, %v", in, got, err)
		}
	}
	if _, err := ParseDuration("1w"); err == nil {
		t.Error("accepted 1w")
	}
}

func TestDownloadURL(t *testing.T) {
	t.Setenv("DOWNLOAD_URL", "https://files.example.com/pastego/")
	if c, err := Load(); err != nil || c.DownloadURL != "https://files.example.com/pastego" {
		t.Fatalf("%q %v", c.DownloadURL, err)
	}
	t.Setenv("DOWNLOAD_URL", "off")
	if c, err := Load(); err != nil || c.DownloadURL != "" {
		t.Fatalf("off: %q %v", c.DownloadURL, err)
	}
	t.Setenv("DOWNLOAD_URL", "javascript:alert(1)")
	if _, err := Load(); err == nil {
		t.Fatal("accepted a URL that isn't http(s)")
	}
}
