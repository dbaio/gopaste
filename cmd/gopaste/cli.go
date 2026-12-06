package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/dbaio/gopaste/internal/client"
	"github.com/dbaio/gopaste/internal/config"
)

const cliMaxInput = 64 << 20 // what send reads from stdin or a file; the server has its own limits

// send: gopaste send [-url URL] [-expires 1h] [-views 1] [-password P] [-mask=false] [file…]
func send(args []string) int {
	fs := flag.NewFlagSet("gopaste send", flag.ContinueOnError)
	url := fs.String("url", os.Getenv("GOPASTE_URL"), "the server, e.g. https://paste.example.com (default $GOPASTE_URL)")
	expires := fs.String("expires", "", "how long the link works: 5m, 1h, 8h, 1d, 7d… (default: the server's, DEFAULT_TTL)")
	views := fs.Int("views", 0, "how many times the secret can be opened (default: the server's, DEFAULT_VIEWS)")
	password := fs.String("password", "", "also require this password (default $GOPASTE_PASSWORD)")
	mask := fs.Bool("mask", false, "hide the text until the recipient clicks Show, or -mask=false to show it at once\n(default: the server's, DEFAULT_HIDE_TEXT)")
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage: gopaste send [flags] [file…]

Shares what comes in on stdin and/or the files named, and prints the link.
Flags go before the files.

  echo 's3cr3t' | gopaste send -views 1 -expires 1h
  gopaste send -expires 1d id_ed25519.pub notes.txt

`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *url == "" {
		fmt.Fprintln(os.Stderr, "gopaste: set the server with -url or GOPASTE_URL")
		return 2
	}
	var ttl time.Duration
	if *expires != "" {
		var err error
		if ttl, err = config.ParseDuration(*expires); err != nil {
			fmt.Fprintln(os.Stderr, "gopaste: -expires:", err)
			return 2
		}
	}
	if *views < 0 {
		fmt.Fprintln(os.Stderr, "gopaste: -views must be at least 1")
		return 2
	}

	opts := client.SendOptions{Expires: ttl, Views: *views, Password: *password, Mask: *mask}
	if opts.Password == "" {
		opts.Password = os.Getenv("GOPASTE_PASSWORD")
	}
	if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice == 0 {
		b, err := io.ReadAll(io.LimitReader(os.Stdin, cliMaxInput))
		if err != nil {
			fmt.Fprintln(os.Stderr, "gopaste:", err)
			return 1
		}
		opts.Text = string(b)
	}
	for _, path := range fs.Args() {
		b, err := readFile(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "gopaste:", err)
			return 1
		}
		opts.Files = append(opts.Files, client.File{Name: filepath.Base(path), Type: mime.TypeByExtension(filepath.Ext(path)), Data: b})
	}
	if strings.TrimSpace(opts.Text) == "" && len(opts.Files) == 0 {
		fmt.Fprintln(os.Stderr, "gopaste: nothing to send: pipe text in, or name files")
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c := &client.Client{Base: *url, UserAgent: "gopaste-cli/" + version}
	// The expiry and views left out are the server's to pick. Hiding the text
	// is this end's (it is inside the encrypted manifest), so it asks the
	// server what its form would do.
	if !flagSet(fs, "mask") {
		d, err := c.Defaults(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, "gopaste:", explain(err))
			return 1
		}
		opts.Mask = d.HideText
	}
	sent, err := c.Send(ctx, opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gopaste:", err)
		return 1
	}
	fmt.Println(sent.Link)
	opens := "1 view"
	if sent.MaxViews != 1 {
		opens = fmt.Sprintf("%d views", sent.MaxViews)
	}
	pw := ""
	if sent.Password {
		pw = ", password protected: send the password some other way"
	}
	fmt.Fprintf(os.Stderr, "Expires %s (in %s), %s%s.\nTo destroy it before then: gopaste delete %s %s\n",
		sent.ExpiresAt.Local().Format("Jan 2 15:04"), time.Until(sent.ExpiresAt).Round(time.Minute), opens, pw,
		strings.TrimSuffix(c.Base, "/")+"/s/"+sent.ID, sent.ManageKey)
	return 0
}

func readFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, cliMaxInput+1))
	if err != nil {
		return nil, err
	}
	if len(b) > cliMaxInput {
		return nil, fmt.Errorf("%s is too large", path)
	}
	return b, nil
}

// open: gopaste open [-o dir] [-password P] [-delete] <link>
func open(args []string) int {
	fs := flag.NewFlagSet("gopaste open", flag.ContinueOnError)
	dir := fs.String("o", ".", "the directory attached files are saved in")
	password := fs.String("password", "", "the secret's password, if it has one (default $GOPASTE_PASSWORD)")
	burn := fs.Bool("delete", false, "then delete the secret, if views are left, so nobody else can open it")
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage: gopaste open [flags] <link>

Uses up one view of the secret: prints its text and saves its files. Quote
the link: shells treat # as the start of a comment.

  gopaste open 'https://paste.example.com/s/…#…'

`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	pw := *password
	if pw == "" {
		pw = os.Getenv("GOPASTE_PASSWORD")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	r, err := client.Open(ctx, nil, fs.Arg(0), pw)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gopaste:", explain(err))
		return 1
	}
	if r.Manifest.Text != "" {
		fmt.Print(r.Manifest.Text)
		if !strings.HasSuffix(r.Manifest.Text, "\n") {
			fmt.Println()
		}
	}
	failed := false
	for i, f := range r.Manifest.Files {
		path, err := save(*dir, safeName(f.Name, i), r.Files[i])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gopaste:", err)
			failed = true
			continue
		}
		fmt.Fprintf(os.Stderr, "Saved %s (%d bytes)\n", path, len(r.Files[i]))
	}
	switch {
	case r.Burned:
		fmt.Fprintln(os.Stderr, "That was the last view: the secret is now destroyed.")
	case *burn:
		if err := client.Burn(ctx, nil, fs.Arg(0), pw); err != nil {
			fmt.Fprintln(os.Stderr, "gopaste: could not delete it:", explain(err))
			return 1
		}
		fmt.Fprintln(os.Stderr, "Deleted: nobody else can open it.")
	default:
		fmt.Fprintf(os.Stderr, "%d of %d views used; to delete it now: gopaste delete '<link>'\n", r.Views, r.MaxViews)
	}
	if failed {
		return 1
	}
	return 0
}

// explain turns the server's refusals into advice.
func explain(err error) string {
	var api *client.APIError
	if !errors.As(err, &api) {
		return err.Error()
	}
	switch {
	case api.PasswordRequired:
		return "this secret needs a password: pass -password or set GOPASTE_PASSWORD"
	case api.AttemptsLeft != nil:
		return fmt.Sprintf("wrong password (%d more tries before the secret is destroyed)", *api.AttemptsLeft)
	case api.Status == 404:
		return "not found: the secret expired, or the link is wrong"
	}
	return api.Error()
}

// safeName keeps the last element of a file name the sender chose, without
// control characters, so it cannot reach outside the directory.
func safeName(name string, i int) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '/' || r == ':' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimLeft(name, ".")
	if strings.TrimSpace(name) == "" {
		return fmt.Sprintf("file-%d", i+1)
	}
	return name
}

// save writes data to dir/name, or to "name (2)" and so on rather than
// overwrite a file.
func save(dir, name string, data []byte) (string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 1; n < 100; n++ {
		path := filepath.Join(dir, name)
		if n > 1 {
			path = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, n, ext))
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if _, err := f.Write(data); err != nil {
			f.Close()
			return "", err
		}
		return path, f.Close()
	}
	return "", fmt.Errorf("could not find a free name for %s in %s", name, dir)
}

// del: gopaste delete <link> <manage-key> | gopaste delete [-password P] <link>
func del(args []string) int {
	fs := flag.NewFlagSet("gopaste delete", flag.ContinueOnError)
	password := fs.String("password", "", "as a recipient: the secret's password, if it has one (default $GOPASTE_PASSWORD)")
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage: gopaste delete <link> <manage-key>
       gopaste delete [-password P] '<link>'

Destroys a secret before it is used up or expires. Its creator gives the key
"gopaste send" printed when it created it; a recipient gives the whole link,
key included, and the password if it has one.

`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() < 1 || fs.NArg() > 2 {
		fs.Usage()
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var err error
	if fs.NArg() == 2 {
		err = client.Delete(ctx, nil, fs.Arg(0), fs.Arg(1))
	} else {
		pw := *password
		if pw == "" {
			pw = os.Getenv("GOPASTE_PASSWORD")
		}
		err = client.Burn(ctx, nil, fs.Arg(0), pw)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gopaste:", explain(err))
		return 1
	}
	fmt.Fprintln(os.Stderr, "Deleted.")
	return 0
}

// flagSet tells whether a flag was given on the command line.
func flagSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}
