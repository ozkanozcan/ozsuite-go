// Package laratrust is roles, permissions and teams for Go, the counterpart of
// the PHP package santigarcor/laratrust. It is a community package, not an
// official Laravel package.
//
// The module needs no framework: the [Laratrust] engine runs on a [Store]
// ([MemoryStore] here, a database store in the Laravel Go adapter
// github.com/ozkanozcan/ozsuite-go/laravelgo/laratrust).
//
//	l := laratrust.New(laratrust.NewMemoryStore(laratrust.DefaultSettings()))
//	l.CreateRole(ctx, "editor")
//	l.CreatePermission(ctx, "posts.edit")
//	role, _ := l.Role(ctx, "editor")
//	role.GivePermission(ctx, "posts.edit")
//
//	user := l.User(laratrust.User(7))
//	user.AddRole(ctx, "editor")
//	ok, _ := user.IsAbleTo(ctx, "posts.*") // true
package laratrust

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Kind is which kind of record a name or key refers to.
type Kind int

// The kinds of record.
const (
	// KindRole is a role.
	KindRole Kind = iota
	// KindPermission is a permission.
	KindPermission
	// KindTeam is a team.
	KindTeam
)

// String returns "role", "permission" or "team".
func (k Kind) String() string {
	switch k {
	case KindRole:
		return "role"
	case KindPermission:
		return "permission"
	default:
		return "team"
	}
}

// DefaultUserType is the user_type stored when [User] builds a [Subject].
const DefaultUserType = "users"

// Subject is the thing that holds roles and permissions: a row of one of your
// user tables. Type is stored in the user_type column of the pivot tables (the
// PHP package stores the model class or its morph alias there).
type Subject struct {
	Type string
	ID   int64
}

// User returns a subject of the default "users" type.
func User(id int64) Subject { return Subject{Type: DefaultUserType, ID: id} }

// CacheKey is the key under which the subject's roles and permissions are
// cached, like the PHP package's laratrustCacheKey().
func (s Subject) CacheKey() string { return fmt.Sprintf("laratrust_user_%s_%d", s.Type, s.ID) }

// Ref is a role, permission or team given by key or by name.
type Ref struct {
	ID    int64
	Name  string
	ByKey bool
}

// ByID returns a reference by key.
func ByID(id int64) Ref { return Ref{ID: id, ByKey: true} }

// ByName returns a reference that is always a name, even if it is made of
// digits.
func ByName(name string) Ref { return Ref{Name: name} }

// String returns the key or the name.
func (r Ref) String() string {
	if r.ByKey {
		return strconv.FormatInt(r.ID, 10)
	}
	return r.Name
}

// ErrInvalidReference means a value that is not a key, a name, a [Ref] or a
// [Record].
var ErrInvalidReference = errors.New("laratrust: a role, permission or team must be an int, a string, a Ref or a Record")

// ToRef turns an int, int64, string, [Ref] or [Record] into a [Ref]. A string
// that is only digits is a key, like the PHP package treats numeric strings.
func ToRef(value any) (Ref, error) {
	switch v := value.(type) {
	case Ref:
		return v, nil
	case Record:
		return ByID(v.ID), nil
	case *Record:
		if v == nil {
			break
		}
		return ByID(v.ID), nil
	case int:
		return ByID(int64(v)), nil
	case int32:
		return ByID(int64(v)), nil
	case int64:
		return ByID(v), nil
	case string:
		if id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
			return ByID(id), nil
		}
		return ByName(v), nil
	}
	return Ref{}, ErrInvalidReference
}

// Record is a role, permission or team row.
type Record struct {
	ID          int64
	Name        string
	DisplayName string
	Description string
	// CreatedAt and UpdatedAt are Unix seconds, 0 when the store keeps none.
	CreatedAt int64
	UpdatedAt int64
}

// NewRecord holds the fields of a role, permission or team to create.
type NewRecord struct {
	Name        string
	DisplayName string
	Description string
}

// SyncChanges is what a sync changed.
type SyncChanges struct {
	Attached []int64
	Detached []int64
}

// Empty reports whether the sync changed nothing.
func (c SyncChanges) Empty() bool { return len(c.Attached) == 0 && len(c.Detached) == 0 }

// RoleAssignment is one stored role of a subject. Team is nil for an
// assignment without a team.
type RoleAssignment struct {
	ID   int64  `json:"id"`
	Team *int64 `json:"team"`
}

// PermissionAssignment is one stored direct permission of a subject.
type PermissionAssignment struct {
	Name string `json:"name"`
	Team *int64 `json:"team"`
}

// StoredAssignments is everything stored about a subject; the cache keeps it
// under the subject's cache key.
type StoredAssignments struct {
	Roles       []RoleAssignment       `json:"roles"`
	Permissions []PermissionAssignment `json:"permissions"`
}

// RoleData is a role's name and permission names. An empty Name means the role
// no longer exists.
type RoleData struct {
	Name        string   `json:"name"`
	Exists      bool     `json:"exists"`
	Permissions []string `json:"permissions"`
}

// Dependents are who depends on a record, so their cached data can be
// forgotten when it changes.
type Dependents struct {
	Roles    []int64
	Subjects []Subject
}

// Errors, for errors.Is.
var (
	// ErrNotFound means a role, permission or team given by name (or key)
	// does not exist.
	ErrNotFound = errors.New("laratrust: not found")
	// ErrDuplicate means a record with the same name already exists.
	ErrDuplicate = errors.New("laratrust: duplicate name")
	// ErrInvalidName means a name that cannot be stored, such as an empty one.
	ErrInvalidName = errors.New("laratrust: invalid name")
	// ErrInvalidParameter means a middleware parameter list that does not fit.
	ErrInvalidParameter = errors.New("laratrust: invalid middleware parameter")
	// ErrSeeder means an invalid seeder structure.
	ErrSeeder = errors.New("laratrust: invalid seeder configuration")
	// ErrSettings means an invalid setting.
	ErrSettings = errors.New("laratrust: invalid settings")
)

func notFound(kind Kind, ref string) error {
	return fmt.Errorf("%w: no %s found for [%s]", ErrNotFound, kind, ref)
}

func duplicate(kind Kind, name string) error {
	return fmt.Errorf("%w: a %s named [%s] already exists", ErrDuplicate, kind, name)
}
