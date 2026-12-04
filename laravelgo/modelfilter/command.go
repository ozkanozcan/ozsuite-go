package modelfilter

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/modelfilter"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
)

// makeCommand is model:filter. "model:filter User" writes app/filters/user_filter.go
// (the directory is ELOQUENTFILTER_PATH); "model:filter Admin/User" writes
// app/filters/admin/user_filter.go. An existing file is only overwritten with
// --force. Unlike PHP there is nothing to register: a Go package is its
// directory.
type makeCommand struct {
	cfg   Config
	force bool
}

func (*makeCommand) Name() string        { return "model:filter" }
func (*makeCommand) Description() string { return "Create A New Eloquent Model Filter" }

func (*makeCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "NAME", Description: "The filter's name, such as User, UserFilter or Admin/User", Required: true}}
}

func (c *makeCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.force, "force", false, "Overwrite the file when it exists")
}

func (c *makeCommand) Run(ctx context.Context, cons *console.Console) error {
	if len(cons.Args) == 0 {
		return console.Usagef("the NAME argument is required")
	}
	name, err := core.ParseFilterName(cons.Args[0])
	if err != nil {
		return err
	}
	base := config.From(ctx).App.BasePath
	dir := resolve(base, c.cfg.Path)
	file := filepath.Join(dir, filepath.FromSlash(name.RelativePath()))
	if _, err := os.Stat(file); err == nil && !c.force {
		return fmt.Errorf("%s Already Exists!", file)
	}
	stub := core.DefaultStub
	if c.cfg.Stub != "" {
		data, err := os.ReadFile(resolve(base, c.cfg.Stub))
		if err != nil {
			return fmt.Errorf("file %q does not exist or is unreadable: %w", c.cfg.Stub, err)
		}
		stub = string(data)
	}
	modelImport := c.cfg.ModelImport
	if modelImport == "" {
		modelImport = modulePath(base) + "/app/models"
	}
	out := core.RenderStub(stub, core.StubValues{
		Name:        name,
		Package:     core.PackageName(strings.Join(append([]string{c.cfg.Path}, name.Directories...), "/")),
		ModelImport: modelImport,
	})
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", filepath.Dir(file), err)
	}
	if err := os.WriteFile(file, []byte(out), 0o644); err != nil {
		return fmt.Errorf("could not write %s: %w", file, err)
	}
	cons.Infof("%s Created Successfully!", name.Class)
	return nil
}

func resolve(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(base, p)
}

// modulePath reads the module path from the go.mod in base, or returns "app".
func modulePath(base string) string {
	f, err := os.Open(filepath.Join(base, "go.mod"))
	if err != nil {
		return "app"
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(scanner.Text()), "module "); ok {
			return path.Clean(strings.Trim(strings.TrimSpace(rest), `"`))
		}
	}
	return "app"
}
