package laratrust

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// SeederConfig says which roles to create, with which permissions, like
// config/laratrust_seeder.php. RolesStructure maps a role to its modules, and
// each module to a comma separated list of abbreviations that PermissionsMap
// expands: "users": "c,r,u" gives users-create, users-read and users-update.
//
// Read it from JSON with [ParseSeederConfig]; the layout is the same as the
// Rust crate's:
//
//	{"truncate_tables": true,
//	 "roles_structure": {"administrator": {"users": "c,r,u,d"}},
//	 "permissions_map": {"c": "create", "r": "read", "u": "update", "d": "delete"}}
type SeederConfig struct {
	// TruncateTables deletes every role and permission (not only the
	// assignments) before seeding.
	TruncateTables bool
	RolesStructure []SeederRole
	PermissionsMap map[string]string
}

// SeederRole is one role of the structure with its modules, in order.
type SeederRole struct {
	Name    string
	Modules []SeederModule
}

// SeederModule is a module and its permission abbreviations ("c,r,u,d").
type SeederModule struct {
	Name          string
	Abbreviations string
}

// DefaultPermissionsMap is the c, r, u, d map of the PHP package.
func DefaultPermissionsMap() map[string]string {
	return map[string]string{"c": "create", "r": "read", "u": "update", "d": "delete"}
}

// ParseSeederConfig reads a SeederConfig from JSON, keeping the order of roles
// and modules. truncate_tables defaults to true and permissions_map to c, r, u, d.
func ParseSeederConfig(data []byte) (SeederConfig, error) {
	cfg := SeederConfig{TruncateTables: true, PermissionsMap: DefaultPermissionsMap()}
	var raw struct {
		Truncate *bool             `json:"truncate_tables"`
		Roles    json.RawMessage   `json:"roles_structure"`
		Map      map[string]string `json:"permissions_map"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return cfg, fmt.Errorf("%w: %v", ErrSeeder, err)
	}
	if raw.Truncate != nil {
		cfg.TruncateTables = *raw.Truncate
	}
	if raw.Map != nil {
		cfg.PermissionsMap = raw.Map
	}
	if len(raw.Roles) > 0 {
		roles, err := orderedObject(raw.Roles)
		if err != nil {
			return cfg, fmt.Errorf("%w: roles_structure: %v", ErrSeeder, err)
		}
		for _, role := range roles {
			modules, err := orderedObject(role.value)
			if err != nil {
				return cfg, fmt.Errorf("%w: role [%s]: %v", ErrSeeder, role.key, err)
			}
			sr := SeederRole{Name: role.key}
			for _, module := range modules {
				var abbreviations string
				if err := json.Unmarshal(module.value, &abbreviations); err != nil {
					return cfg, fmt.Errorf("%w: role [%s], module [%s] must be a string", ErrSeeder, role.key, module.key)
				}
				sr.Modules = append(sr.Modules, SeederModule{Name: module.key, Abbreviations: abbreviations})
			}
			cfg.RolesStructure = append(cfg.RolesStructure, sr)
		}
	}
	return cfg, nil
}

type orderedEntry struct {
	key   string
	value json.RawMessage
}

// orderedObject decodes a JSON object keeping the order of its keys.
func orderedObject(data json.RawMessage) ([]orderedEntry, error) {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("expected an object")
	}
	var out []orderedEntry
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		out = append(out, orderedEntry{key: keyTok.(string), value: value})
	}
	return out, nil
}

// PlannedRole is one role the seeder will create, with its permissions.
type PlannedRole struct {
	Role        NewRecord
	Permissions []NewRecord
}

// Plan expands the structure into the roles and permissions to create. An
// abbreviation PermissionsMap does not define is an ErrSeeder.
func (c SeederConfig) Plan() ([]PlannedRole, error) {
	var plan []PlannedRole
	for _, role := range c.RolesStructure {
		var permissions []NewRecord
		for _, module := range role.Modules {
			for _, abbreviation := range strings.Split(module.Abbreviations, ",") {
				abbreviation = strings.TrimSpace(abbreviation)
				if abbreviation == "" {
					continue
				}
				word, ok := c.PermissionsMap[abbreviation]
				if !ok {
					return nil, fmt.Errorf("%w: role [%s], module [%s]: [%s] is not in permissions_map", ErrSeeder, role.Name, module.Name, abbreviation)
				}
				display := ucfirst(word) + " " + ucfirst(module.Name)
				permissions = append(permissions, NewRecord{Name: module.Name + "-" + word, DisplayName: display, Description: display})
			}
		}
		display := ucwords(strings.ReplaceAll(role.Name, "_", " "))
		plan = append(plan, PlannedRole{Role: NewRecord{Name: role.Name, DisplayName: display, Description: display}, Permissions: permissions})
	}
	return plan, nil
}

func ucfirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

func ucwords(s string) string {
	words := strings.Split(s, " ")
	for i, w := range words {
		words[i] = ucfirst(w)
	}
	return strings.Join(words, " ")
}

// SeedReport is what a seeder run did.
type SeedReport struct {
	RolesCreated, RolesExisting, PermissionsCreated, PermissionsExisting int
}

// Seed creates the roles and permissions of a SeederConfig and syncs each
// role's permissions. Roles and permissions that already exist (by name) are
// reused. With TruncateTables every assignment, role and permission is deleted
// first, otherwise only the assignments.
func (l *Laratrust) Seed(ctx context.Context, cfg SeederConfig) (SeedReport, error) {
	var report SeedReport
	plan, err := cfg.Plan()
	if err != nil {
		return report, err
	}
	if err := l.store.Truncate(ctx, cfg.TruncateTables); err != nil {
		return report, err
	}
	for _, planned := range plan {
		_, existing, err := l.store.FindByName(ctx, KindRole, planned.Role.Name)
		if err != nil {
			return report, err
		}
		role, err := l.FirstOrCreate(ctx, KindRole, planned.Role)
		if err != nil {
			return report, err
		}
		if existing {
			report.RolesExisting++
		} else {
			report.RolesCreated++
		}
		var ids []any
		for _, p := range planned.Permissions {
			_, existing, err := l.store.FindByName(ctx, KindPermission, p.Name)
			if err != nil {
				return report, err
			}
			rec, err := l.FirstOrCreate(ctx, KindPermission, p)
			if err != nil {
				return report, err
			}
			if existing {
				report.PermissionsExisting++
			} else {
				report.PermissionsCreated++
			}
			ids = append(ids, rec.ID)
		}
		if err := l.RoleByID(role.ID).SyncPermissions(ctx, ids...); err != nil {
			return report, err
		}
	}
	return report, nil
}
