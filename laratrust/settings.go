package laratrust

import "fmt"

// Tables are the table names (laratrust.tables).
type Tables struct {
	Roles          string
	Permissions    string
	Teams          string
	RoleUser       string
	PermissionUser string
	PermissionRole string
}

// ForeignKeys are the column names of the pivot tables (laratrust.foreign_keys).
type ForeignKeys struct {
	User       string
	Role       string
	Permission string
	Team       string
}

// CacheSettings configure the cache of roles and permissions across requests.
type CacheSettings struct {
	Enabled bool
	// ExpirationSeconds is how long entries live.
	ExpirationSeconds int
}

// Handling is what the middleware does with a refused request.
type Handling struct {
	// Redirect redirects to RedirectURL instead of aborting.
	Redirect bool
	// AbortCode and AbortMessage are the status and message of an abort.
	AbortCode    int
	AbortMessage string
	// RedirectURL, RedirectMessageKey and RedirectMessage describe a redirect;
	// an empty message flashes nothing.
	RedirectURL        string
	RedirectMessageKey string
	RedirectMessage    string
}

// Settings is everything the engine reads.
type Settings struct {
	Tables      Tables
	ForeignKeys ForeignKeys
	Cache       CacheSettings
	// Teams turns the teams feature on (laratrust.teams.enabled).
	Teams bool
	// TeamsStrictCheck makes a check without a team match only assignments
	// without a team (laratrust.teams.strict_check).
	TeamsStrictCheck bool
	Handling         Handling
	// PermissionsAsGates allows checking permissions as gates.
	PermissionsAsGates bool
}

// DefaultSettings returns the defaults of the PHP package.
func DefaultSettings() Settings {
	return Settings{
		Tables: Tables{
			Roles: "roles", Permissions: "permissions", Teams: "teams",
			RoleUser: "role_user", PermissionUser: "permission_user", PermissionRole: "permission_role",
		},
		ForeignKeys: ForeignKeys{User: "user_id", Role: "role_id", Permission: "permission_id", Team: "team_id"},
		Cache:       CacheSettings{ExpirationSeconds: 3600},
		Handling: Handling{
			AbortCode:          403,
			AbortMessage:       "User does not have any of the necessary access rights.",
			RedirectURL:        "/home",
			RedirectMessageKey: "error",
		},
	}
}

// Validate checks that every table and column name is a plain identifier
// (letters, digits and underscores), so the names can be put into SQL safely.
func (s Settings) Validate() error {
	for _, item := range []struct{ name, value string }{
		{"tables.roles", s.Tables.Roles}, {"tables.permissions", s.Tables.Permissions}, {"tables.teams", s.Tables.Teams},
		{"tables.role_user", s.Tables.RoleUser}, {"tables.permission_user", s.Tables.PermissionUser},
		{"tables.permission_role", s.Tables.PermissionRole},
		{"foreign_keys.user", s.ForeignKeys.User}, {"foreign_keys.role", s.ForeignKeys.Role},
		{"foreign_keys.permission", s.ForeignKeys.Permission}, {"foreign_keys.team", s.ForeignKeys.Team},
	} {
		if !isIdentifier(item.value) {
			return fmt.Errorf("%w: %s must be letters, digits and underscores, got [%s]", ErrSettings, item.name, item.value)
		}
	}
	if s.Cache.Enabled && s.Cache.ExpirationSeconds <= 0 {
		return fmt.Errorf("%w: cache.expiration_seconds must be greater than zero", ErrSettings)
	}
	return nil
}

func isIdentifier(v string) bool {
	if v == "" || len(v) > 64 || (v[0] >= '0' && v[0] <= '9') {
		return false
	}
	for _, c := range v {
		if !(c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}
