package laratrust

import (
	"context"
	"fmt"
	"strings"
)

// Options are the team and the options that follow the names in a middleware
// parameter list.
type Options struct {
	// Team is the team as written (a key or a name), empty for none.
	Team string
	// RequireAll requires every name.
	RequireAll bool
	// Guards are the guards that were named. They are parsed so strings written
	// for the PHP package keep working, but the Laravel Go adapter resolves the
	// user through the application's guard and does not use them.
	Guards []string
}

// ParseOptions parses the parameters after the names (each may hold several
// values separated by "|"): an optional team, then require_all and
// guard:{name}|{name}. A parameter that does not fit is an
// ErrInvalidParameter, so a mistyped team is never ignored. The 8.x forms
// ("require_all|guard:web|guard:admin") work too.
func ParseOptions(parameters ...string) (Options, error) {
	var o Options
	inOptions, inGuards := false, false
	for _, parameter := range parameters {
		for _, option := range strings.Split(parameter, "|") {
			switch {
			case option == "":
			case option == "require_all":
				o.RequireAll, inOptions, inGuards = true, true, false
			case strings.HasPrefix(option, "guard:"):
				o.Guards = append(o.Guards, strings.TrimPrefix(option, "guard:"))
				inOptions, inGuards = true, true
			case inGuards:
				o.Guards = append(o.Guards, option)
			case !inOptions && o.Team == "":
				o.Team = option
			default:
				return o, fmt.Errorf("%w: unexpected parameter [%s]; the team must come before the options", ErrInvalidParameter, option)
			}
		}
	}
	return o, nil
}

// RequirementKind is which middleware a [Requirement] stands for.
type RequirementKind int

const (
	// RequireRoles is the role middleware.
	RequireRoles RequirementKind = iota
	// RequirePermissions is the permission middleware.
	RequirePermissions
	// RequireAbility is the ability middleware: roles and permissions together.
	RequireAbility
)

// Requirement is what a route requires, parsed from the PHP package's
// middleware parameter strings such as "admin|editor,my-team,require_all".
type Requirement struct {
	Kind        RequirementKind
	Names       []string
	Permissions []string // only for RequireAbility
	Options     Options
}

// RolesRequirement parses the parameter string after "role:".
func RolesRequirement(spec string) (Requirement, error) {
	return parseSpec(RequireRoles, spec)
}

// PermissionsRequirement parses the parameter string after "permission:".
func PermissionsRequirement(spec string) (Requirement, error) {
	return parseSpec(RequirePermissions, spec)
}

// AbilityRequirement parses the parameter string after "ability:", such as
// "admin|owner,posts.edit,my-team".
func AbilityRequirement(spec string) (Requirement, error) {
	parts := strings.Split(spec, ",")
	if len(parts) < 2 {
		return Requirement{}, fmt.Errorf("%w: the ability middleware needs roles and permissions", ErrInvalidParameter)
	}
	o, err := ParseOptions(parts[2:]...)
	if err != nil {
		return Requirement{}, err
	}
	return Requirement{Kind: RequireAbility, Names: Names(parts[0]), Permissions: Names(parts[1]), Options: o}, nil
}

func parseSpec(kind RequirementKind, spec string) (Requirement, error) {
	parts := strings.Split(spec, ",")
	o, err := ParseOptions(parts[1:]...)
	if err != nil {
		return Requirement{}, err
	}
	return Requirement{Kind: kind, Names: Names(parts[0]), Options: o}, nil
}

// WithTeam scopes the requirement to a team (a key or a name).
func (r Requirement) WithTeam(team string) Requirement {
	r.Options.Team = team
	return r
}

// WithRequireAll requires every name (validate_all for an ability).
func (r Requirement) WithRequireAll() Requirement {
	r.Options.RequireAll = true
	return r
}

// Parameters returns the parameter string, like the PHP package's using()
// helpers build it.
func (r Requirement) Parameters() string {
	parts := []string{strings.Join(r.Names, "|")}
	if r.Kind == RequireAbility {
		parts = append(parts, strings.Join(r.Permissions, "|"))
	}
	if r.Options.Team != "" {
		parts = append(parts, r.Options.Team)
	}
	var options []string
	if r.Options.RequireAll {
		options = append(options, "require_all")
	}
	if len(r.Options.Guards) > 0 {
		options = append(options, "guard:"+strings.Join(r.Options.Guards, "|"))
	}
	if len(options) > 0 {
		parts = append(parts, strings.Join(options, ","))
	}
	return strings.Join(parts, ",")
}

// Passes reports whether the user passes the requirement.
func (r Requirement) Passes(ctx context.Context, user *UserHandle) (bool, error) {
	if r.Options.Team != "" {
		user = user.InTeam(r.Options.Team)
	}
	switch r.Kind {
	case RequireRoles:
		return user.HasRoles(ctx, r.Names, r.Options.RequireAll)
	case RequirePermissions:
		return user.HasPermissions(ctx, r.Names, r.Options.RequireAll)
	default:
		return user.Ability(ctx, r.Names, r.Permissions, r.Options.RequireAll)
	}
}
