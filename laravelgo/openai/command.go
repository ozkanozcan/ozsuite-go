package openai

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/console"
)

const envKeys = "OPENAI_API_KEY=\nOPENAI_ORGANIZATION=\n"

type envOutcome int

const (
	envAdded envOutcome = iota
	envPresent
	envMissing
	envFailed
)

// addEnvKeys appends the blank OpenAI variables to path unless it already mentions OPENAI_API_KEY.
func addEnvKeys(path string) envOutcome {
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return envMissing
		}

		return envFailed
	}
	if strings.Contains(string(content), "OPENAI_API_KEY") {
		return envPresent
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return envFailed
	}
	defer func() { _ = f.Close() }()
	sep := ""
	if len(content) > 0 && !strings.HasSuffix(string(content), "\n") {
		sep = "\n"
	}
	if _, err := f.WriteString(sep + "\n" + envKeys); err != nil {
		return envFailed
	}

	return envAdded
}

// installCommand is openai:install: it adds the environment variables to .env and .env.example.
type installCommand struct {
	path string
}

// Name implements laravel.Command.
func (*installCommand) Name() string { return "openai:install" }

// Description implements laravel.Command.
func (*installCommand) Description() string { return "Prepares the OpenAI client for use" }

// Flags implements the optional flags interface of laravel.Command.
func (c *installCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.path, "path", ".", "Project directory that holds .env")
}

// Run implements laravel.Command.
func (c *installCommand) Run(_ context.Context, out *console.Console) error {
	out.Info("Installing OpenAI for Laravel Go.")
	out.NewLine()
	for _, name := range []string{".env", ".env.example"} {
		switch addEnvKeys(filepath.Join(c.path, name)) {
		case envAdded:
			out.Linef("%s: OPENAI_API_KEY and OPENAI_ORGANIZATION variables added.", name)
		case envPresent:
			out.Linef("%s: variables already exist.", name)
		case envMissing:
			out.Linef("%s: file not found, skipped.", name)
		case envFailed:
			out.Linef("%s: file is not writable.", name)
		}
	}
	out.NewLine()
	out.Line("Repository: https://github.com/ozkanozcan/ozsuite-go")
	out.Line("OpenAI API reference: https://platform.openai.com/docs/api-reference")
	out.NewLine()
	out.Info("Open your .env and add your OpenAI API key and organization id.")

	return nil
}
