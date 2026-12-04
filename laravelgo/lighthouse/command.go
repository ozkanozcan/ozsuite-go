package lighthouse

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"

	"go.laravel.com/config"
	"go.laravel.com/console"
)

// printCommand is lighthouse:print-schema.
type printCommand struct {
	pkg               *Package
	sort, json, write bool
}

func (*printCommand) Name() string { return "lighthouse:print-schema" }
func (*printCommand) Description() string {
	return "Compile the GraphQL schema and print the result"
}

func (c *printCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.sort, "sort", false, "Sort types, fields, arguments and enum values alphabetically")
	flags.BoolVar(&c.json, "json", false, "Output the introspection result as JSON instead of SDL")
	flags.BoolVar(&c.write, "write", false, "Write to storage/app/lighthouse-schema.graphql (or .json) instead of printing")
}

func (c *printCommand) Run(ctx context.Context, out *console.Console) error {
	if c.sort && c.json {
		out.Error("--sort option is not supported with --json")
		return console.Exit(1)
	}
	server, err := c.pkg.Server()
	if err != nil {
		out.Error(err.Error())
		return console.Exit(1)
	}

	var output, extension string
	if c.json {
		raw, err := server.IntrospectionJSON()
		if err != nil {
			out.Error(err.Error())
			return console.Exit(1)
		}
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, raw, "", "  "); err != nil {
			out.Error(err.Error())
			return console.Exit(1)
		}
		output, extension = pretty.String(), "json"
	} else {
		output, extension = server.PrintSchema(c.sort), "graphql"
	}

	if !c.write {
		out.Line(output)
		return nil
	}
	storage := c.pkg.rt.Load().storage
	if cfg := config.From(ctx); cfg != nil {
		storage = cfg.App.StoragePath
	}
	path := storage("app", "lighthouse-schema."+extension)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		out.Error("Could not create " + filepath.Dir(path) + ": " + err.Error())
		return console.Exit(1)
	}
	if err := os.WriteFile(path, []byte(output), 0o644); err != nil {
		out.Error("Could not write " + path + ": " + err.Error())
		return console.Exit(1)
	}
	out.Info("Wrote schema to " + path + ".")
	return nil
}

// validateCommand is lighthouse:validate-schema.
type validateCommand struct{ pkg *Package }

func (*validateCommand) Name() string        { return "lighthouse:validate-schema" }
func (*validateCommand) Description() string { return "Validate the GraphQL schema definition" }

func (c *validateCommand) Run(_ context.Context, out *console.Console) error {
	if _, err := c.pkg.Server(); err != nil {
		out.Error(err.Error())
		return console.Exit(1)
	}
	out.Info("The defined schema is valid.")
	return nil
}
