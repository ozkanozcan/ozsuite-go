package laratrust

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/laratrust"
	laravel "go.laravel.com"
	"go.laravel.com/console"
)

func commands() []laravel.Command {
	return []laravel.Command{
		&seederCommand{},
		&createCommand{name: "laratrust:role", kind: core.KindRole, description: "Create a role"},
		&createCommand{name: "laratrust:permission", kind: core.KindPermission, description: "Create a permission"},
		&createCommand{name: "laratrust:team", kind: core.KindTeam, description: "Create a team"},
		&addRoleCommand{},
		&listCommand{},
	}
}

// seederCommand is laratrust:seeder: it creates the roles and permissions of
// the seeder file.
type seederCommand struct {
	file string
	keep bool
}

func (*seederCommand) Name() string { return "laratrust:seeder" }
func (*seederCommand) Description() string {
	return "Create the roles and permissions of the seeder file"
}
func (c *seederCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.file, "file", "", "A seeder file to use instead of LARATRUST_SEEDER_FILE")
	f.BoolVar(&c.keep, "keep", false, "Keep the existing roles and permissions; only the assignments are removed")
}
func (c *seederCommand) Run(ctx context.Context, out *console.Console) error {
	path := c.file
	if path == "" {
		path = ConfigFrom(ctx).SeederFile
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("the seeder file [%s] could not be read: %w", path, err)
	}
	cfg, err := core.ParseSeederConfig(data)
	if err != nil {
		return err
	}
	if c.keep {
		cfg.TruncateTables = false
	}
	r, err := From(ctx).Seed(ctx, cfg)
	if err != nil {
		return err
	}
	out.Success(fmt.Sprintf("Roles: %d created, %d existing. Permissions: %d created, %d existing.",
		r.RolesCreated, r.RolesExisting, r.PermissionsCreated, r.PermissionsExisting))
	return nil
}

// createCommand creates a role, permission or team.
type createCommand struct {
	name, description string
	kind              core.Kind
	display, desc     string
}

func (c *createCommand) Name() string        { return c.name }
func (c *createCommand) Description() string { return c.description }
func (c *createCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "The unique name", Required: true}}
}
func (c *createCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.display, "display-name", "", "A human readable name")
	f.StringVar(&c.desc, "description", "", "A description")
}
func (c *createCommand) Run(ctx context.Context, out *console.Console) error {
	args := out.Args
	if len(args) == 0 {
		return fmt.Errorf("the name is required")
	}
	rec, err := From(ctx).Create(ctx, c.kind, core.NewRecord{Name: args[0], DisplayName: c.display, Description: c.desc})
	if err != nil {
		return err
	}
	out.Success(fmt.Sprintf("Created %s [%s] with key %d.", c.kind, rec.Name, rec.ID))
	return nil
}

// addRoleCommand is laratrust:add-role.
type addRoleCommand struct {
	team, userType string
}

func (*addRoleCommand) Name() string        { return "laratrust:add-role" }
func (*addRoleCommand) Description() string { return "Give a user a role" }
func (*addRoleCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "user", Description: "The user's key", Required: true},
		{Name: "role", Description: "The role's name or key", Required: true},
	}
}
func (c *addRoleCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.team, "team", "", "Give the role in this team (a name or key)")
	f.StringVar(&c.userType, "user-type", "", "The user_type of the user; defaults to LARATRUST_USER_TYPE")
}
func (c *addRoleCommand) Run(ctx context.Context, out *console.Console) error {
	args := out.Args
	if len(args) < 2 {
		return fmt.Errorf("the user and the role are required")
	}
	var id int64
	if _, err := fmt.Sscanf(args[0], "%d", &id); err != nil {
		return fmt.Errorf("the user must be a number: %w", err)
	}
	userType := c.userType
	if userType == "" {
		userType = ConfigFrom(ctx).UserType
	}
	handle := From(ctx).User(core.Subject{Type: userType, ID: id})
	if c.team != "" {
		handle = handle.InTeam(c.team)
	}
	if err := handle.AddRole(ctx, args[1]); err != nil {
		return err
	}
	out.Success(fmt.Sprintf("User %d has the role [%s].", id, args[1]))
	return nil
}

// listCommand is laratrust:list.
type listCommand struct{}

func (*listCommand) Name() string        { return "laratrust:list" }
func (*listCommand) Description() string { return "List the roles with their permissions" }
func (*listCommand) Run(ctx context.Context, out *console.Console) error {
	engine := From(ctx)
	roles, err := engine.All(ctx, core.KindRole)
	if err != nil {
		return err
	}
	var rows [][]string
	for _, role := range roles {
		perms, err := engine.RoleByID(role.ID).Permissions(ctx)
		if err != nil {
			return err
		}
		names := make([]string, len(perms))
		for i, p := range perms {
			names[i] = p.Name
		}
		rows = append(rows, []string{fmt.Sprint(role.ID), role.Name, strings.Join(names, ", ")})
	}
	out.Table([]string{"ID", "Role", "Permissions"}, rows)
	return nil
}
