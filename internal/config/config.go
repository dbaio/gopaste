// Package config loads runtime settings from environment variables.
package config

import (
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Config struct {
	ListenAddr string
	RedisURL   string
	PublicURL  string
	AppName    string

	// Where the command line's release archives are, for the /cli page;
	// "" hides the download instructions.
	DownloadURL string

	MaxTTL      time.Duration // the longest a secret may live
	MaxViews    int           // the most views a secret may allow
	MaxTextSize int64         // bytes of text in one secret
	MaxFileSize int64         // bytes of each attached file
	MaxFiles    int           // files attached to one secret (0 = no attachments)
	MaxAttempts int           // wrong passwords before a secret is destroyed (0 = no limit)
	ViewLog     bool          // note each viewer's IP address and browser, for the creator

	// What a new secret gets unless its sender picks otherwise: the form
	// starts with these, and the API (so the command line) falls back on the
	// expiry and views.
	DefaultTTL      time.Duration
	DefaultViews    int
	DefaultPassword bool // the form starts with "Require a password" on
	DefaultHideText bool // the form starts with "Hide the text" on

	RateLimit   int // API calls per minute per IP (0 disables)
	CreateLimit int // new secrets per minute per IP (0 disables)
	ProxyHops   int // trusted reverse proxies in front (0 = ignore X-Forwarded-*)

	AllowedNetworks []netip.Prefix // who may reach the app at all; empty = anyone
	CreateNetworks  []netip.Prefix // who may create secrets; empty = anyone allowed in

	LogLevel     string
	LogFormat    string
	ShutdownWait time.Duration
}

func Load() (Config, error) {
	c := Config{
		ListenAddr:   env("LISTEN_ADDR", ":8080"),
		RedisURL:     env("REDIS_URL", "redis://localhost:6379/0"),
		PublicURL:    strings.TrimRight(env("PUBLIC_URL", ""), "/"),
		AppName:      env("APP_NAME", "pastego"),
		DownloadURL:  strings.TrimRight(env("DOWNLOAD_URL", DefaultDownloadURL), "/"),
		LogLevel:     env("LOG_LEVEL", "info"),
		LogFormat:    env("LOG_FORMAT", "text"),
		ShutdownWait: 10 * time.Second,
	}

	var err error
	if c.MaxTTL, err = envDuration("MAX_TTL", 7*24*time.Hour); err != nil {
		return c, err
	}
	if c.DefaultTTL, err = envDuration("DEFAULT_TTL", time.Hour); err != nil {
		return c, err
	}
	if c.MaxViews, err = envInt("MAX_VIEWS", 100); err != nil {
		return c, err
	}
	if c.MaxTextSize, err = envSize("MAX_TEXT_SIZE", 512<<10); err != nil {
		return c, err
	}
	if c.MaxFileSize, err = envSize("MAX_FILE_SIZE", 1<<20); err != nil {
		return c, err
	}
	if c.MaxFiles, err = envInt("MAX_FILES", 3); err != nil {
		return c, err
	}
	if c.MaxAttempts, err = envInt("MAX_PASSWORD_ATTEMPTS", 5); err != nil {
		return c, err
	}
	if c.ViewLog, err = envBool("VIEW_LOG", true); err != nil {
		return c, err
	}
	if c.DefaultViews, err = envInt("DEFAULT_VIEWS", 1); err != nil {
		return c, err
	}
	if c.DefaultPassword, err = envBool("DEFAULT_PASSWORD", false); err != nil {
		return c, err
	}
	if c.DefaultHideText, err = envBool("DEFAULT_HIDE_TEXT", true); err != nil {
		return c, err
	}
	if c.RateLimit, err = envInt("RATE_LIMIT", 300); err != nil {
		return c, err
	}
	if c.CreateLimit, err = envInt("CREATE_RATE_LIMIT", 30); err != nil {
		return c, err
	}
	if c.ProxyHops, err = envHops("TRUST_PROXY"); err != nil {
		return c, err
	}
	if c.AllowedNetworks, err = envNetworks("ALLOWED_NETWORKS"); err != nil {
		return c, err
	}
	if c.CreateNetworks, err = envNetworks("CREATE_NETWORKS"); err != nil {
		return c, err
	}

	if strings.EqualFold(c.DownloadURL, "off") {
		c.DownloadURL = ""
	}

	switch {
	case c.DownloadURL != "" && !strings.HasPrefix(c.DownloadURL, "https://") && !strings.HasPrefix(c.DownloadURL, "http://"):
		return c, fmt.Errorf("DOWNLOAD_URL must be an http(s) URL, or off")
	case c.MaxTTL < time.Minute:
		return c, fmt.Errorf("MAX_TTL must be at least 1m")
	case c.DefaultTTL < time.Minute || c.DefaultTTL > c.MaxTTL:
		return c, fmt.Errorf("DEFAULT_TTL must be between 1m and MAX_TTL (%s)", c.MaxTTL)
	case c.MaxViews < 1:
		return c, fmt.Errorf("MAX_VIEWS must be at least 1")
	case c.DefaultViews < 1 || c.DefaultViews > c.MaxViews:
		return c, fmt.Errorf("DEFAULT_VIEWS must be between 1 and MAX_VIEWS (%d)", c.MaxViews)
	case c.MaxTextSize < 1:
		return c, fmt.Errorf("MAX_TEXT_SIZE must be positive")
	case c.MaxFiles < 0:
		return c, fmt.Errorf("MAX_FILES must not be negative")
	case c.MaxFiles > 0 && c.MaxFileSize < 1:
		return c, fmt.Errorf("MAX_FILE_SIZE must be positive")
	case c.MaxAttempts < 0:
		return c, fmt.Errorf("MAX_PASSWORD_ATTEMPTS must not be negative")
	case c.RateLimit < 0 || c.CreateLimit < 0:
		return c, fmt.Errorf("RATE_LIMIT and CREATE_RATE_LIMIT must not be negative")
	}
	return c, nil
}

// DefaultDownloadURL is where the CI publishes the command line: the latest
// GitHub release, whose archives are named pastego_<os>_<arch>.tar.gz (.zip
// for Windows).
const DefaultDownloadURL = "https://github.com/dbaio/pastego/releases/latest/download"

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

// envBool accepts on/off as well as true/false and 1/0.
func envBool(key string, def bool) (bool, error) {
	v := strings.ToLower(env(key, ""))
	switch v {
	case "":
		return def, nil
	case "on":
		return true, nil
	case "off":
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s: %q is not on/off", key, v)
	}
	return b, nil
}

func envInt(key string, def int) (int, error) {
	v := env(key, "")
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not an integer", key, v)
	}
	return n, nil
}

// envHops reads how many reverse proxies to trust: false/true or a count
// (e.g. 2 for a load balancer in front of nginx).
func envHops(key string) (int, error) {
	v := env(key, "false")
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return n, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a boolean or a number of proxies", key, v)
	}
	if b {
		return 1, nil
	}
	return 0, nil
}

// envNetworks reads a list of networks separated by commas or spaces, in CIDR
// notation or as single addresses ("10.0.0.0/8, 192.168.1.20, fd00::/8").
func envNetworks(key string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range strings.FieldsFunc(env(key, ""), func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		p, err := ParseNetwork(s)
		if err != nil {
			return nil, fmt.Errorf("%s: %q is not a network (10.0.0.0/8) or an address", key, s)
		}
		out = append(out, p)
	}
	return out, nil
}

// ParseNetwork reads a network in CIDR notation, or a single address as a
// network of one.
func ParseNetwork(s string) (netip.Prefix, error) {
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return netip.Prefix{}, err
		}
		p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-unmapBits(p.Addr()))
		if !p.IsValid() {
			return netip.Prefix{}, fmt.Errorf("%q is not a network", s)
		}
		return p.Masked(), nil
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), nil
}

// unmapBits is how many bits Unmap takes off an IPv4-mapped IPv6 address.
func unmapBits(a netip.Addr) int {
	if a.Is4In6() {
		return 96
	}
	return 0
}

// ParseDuration accepts Go durations ("72h") plus a day suffix ("7d").
func ParseDuration(v string) (time.Duration, error) {
	if days, ok := strings.CutSuffix(v, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil {
			return 0, fmt.Errorf("%q is not a duration", v)
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%q is not a duration", v)
	}
	return d, nil
}

func envDuration(key string, def time.Duration) (time.Duration, error) {
	v := env(key, "")
	if v == "" {
		return def, nil
	}
	d, err := ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return d, nil
}

// envSize accepts plain byte counts or KB/MB/GB suffixes (binary multiples).
func envSize(key string, def int64) (int64, error) {
	v := strings.ToUpper(env(key, ""))
	if v == "" {
		return def, nil
	}
	mult := int64(1)
	for _, u := range []struct {
		suffix string
		mult   int64
	}{{"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10}, {"G", 1 << 30}, {"M", 1 << 20}, {"K", 1 << 10}, {"B", 1}} {
		if s, ok := strings.CutSuffix(v, u.suffix); ok {
			v, mult = strings.TrimSpace(s), u.mult
			break
		}
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a size", key, v)
	}
	return n * mult, nil
}
