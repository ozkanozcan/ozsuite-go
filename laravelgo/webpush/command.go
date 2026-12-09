package webpush

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/webpush"
	"go.laravel.com/config"
	"go.laravel.com/console"
)

// vapidCommand is webpush:vapid: it generates a VAPID key pair and writes it
// to .env, or prints it with --show.
type vapidCommand struct {
	p     *Package
	show  bool
	force bool
}

func (*vapidCommand) Name() string        { return "webpush:vapid" }
func (*vapidCommand) Description() string { return "Generate VAPID keys" }

func (c *vapidCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.show, "show", false, "Display the keys instead of modifying files")
	flags.BoolVar(&c.force, "force", false, "Replace keys that are already set, which invalidates every stored subscription")
}

func envLine(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?` + name + `[ \t]*=(.*)$`)
}

var (
	publicKeyLine  = envLine("VAPID_PUBLIC_KEY")
	privateKeyLine = envLine("VAPID_PRIVATE_KEY")
)

func (c *vapidCommand) Run(_ context.Context, out *console.Console) error {
	keys, err := core.GenerateVAPIDKeys()
	if err != nil {
		return err
	}
	public, private := "VAPID_PUBLIC_KEY="+keys.PublicKey(), "VAPID_PRIVATE_KEY="+keys.PrivateKey()

	if c.show {
		out.Line(public)
		out.Line(private)

		return nil
	}

	path := c.p.Config().EnvFile
	if path == "" {
		path = filepath.Join(config.Root(), ".env")
	}
	contents, err := os.ReadFile(path)
	mode := fs.FileMode(0o600)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		contents = nil
	case err != nil:
		return err
	default:
		if info, statErr := os.Stat(path); statErr == nil {
			mode = info.Mode().Perm()
		}
	}

	text := string(contents)
	if !c.force && (c.p.Config().PublicKey != "" || hasValue(publicKeyLine, text) || hasValue(privateKeyLine, text)) {
		return errors.New("VAPID keys are already set; pass `--force` to replace them, which makes every stored push subscription unusable until the browsers subscribe again")
	}

	text = setLine(text, publicKeyLine, public)
	text = setLine(text, privateKeyLine, private)
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		return err
	}

	out.Success("VAPID keys set successfully.")
	out.Line("Use the public key as applicationServerKey in the browser: " + keys.PublicKey())

	return nil
}

func hasValue(line *regexp.Regexp, text string) bool {
	for _, match := range line.FindAllStringSubmatch(text, -1) {
		if value := strings.Trim(strings.TrimSpace(match[1]), `"'`); value != "" && value != "null" {
			return true
		}
	}

	return false
}

func setLine(text string, line *regexp.Regexp, value string) string {
	if line.MatchString(text) {
		return line.ReplaceAllLiteralString(text, value)
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}

	return text + value + "\n"
}
