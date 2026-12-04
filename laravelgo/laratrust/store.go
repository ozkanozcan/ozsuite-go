package laratrust

import (
	"context"
	"fmt"
	"sort"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/laratrust"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/event"
)

// Store is the [core.Store] on the framework's database: the roles,
// permissions, teams, role_user, permission_user and permission_role tables the
// package's migration creates (names and columns come from the settings). It
// uses the connection the context carries, caches roles and permissions in the
// framework's default cache when the cache setting is on, and dispatches events
// through the framework.
type Store struct {
	settings core.Settings
}

// NewStore returns a store on these settings.
func NewStore(settings core.Settings) *Store { return &Store{settings: settings} }

// Settings implements core.Store.
func (s *Store) Settings() core.Settings { return s.settings }

type recordRow struct {
	ID          int64
	Name        string
	DisplayName *string
	Description *string
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
}

func (r recordRow) record() core.Record {
	rec := core.Record{ID: r.ID, Name: r.Name}
	if r.DisplayName != nil {
		rec.DisplayName = *r.DisplayName
	}
	if r.Description != nil {
		rec.Description = *r.Description
	}
	if r.CreatedAt != nil {
		rec.CreatedAt = r.CreatedAt.Unix()
	}
	if r.UpdatedAt != nil {
		rec.UpdatedAt = r.UpdatedAt.Unix()
	}
	return rec
}

type idTeamRow struct {
	ID   int64
	Team *int64
}

type nameTeamRow struct {
	Name string
	Team *int64
}

type pairRow struct {
	A int64
	B string
}

type keyNameRow struct {
	Key  int64
	Name string
}

func (s *Store) table(kind core.Kind) string {
	switch kind {
	case core.KindRole:
		return s.settings.Tables.Roles
	case core.KindPermission:
		return s.settings.Tables.Permissions
	}
	return s.settings.Tables.Teams
}

// pivot returns the pivot table and key column of roles or permissions given to
// subjects.
func (s *Store) pivot(kind core.Kind) (string, string) {
	if kind == core.KindRole {
		return s.settings.Tables.RoleUser, s.settings.ForeignKeys.Role
	}
	return s.settings.Tables.PermissionUser, s.settings.ForeignKeys.Permission
}

var recordColumns = []string{"id", "name", "display_name", "description", "created_at", "updated_at"}

func qualified(alias string, columns []string) []string {
	out := make([]string, len(columns))
	for i, c := range columns {
		out[i] = alias + "." + c
	}
	return out
}

func whereTeam(q *db.Query, column string, team *int64) *db.Query {
	if team == nil {
		return q.WhereNull(column)
	}
	return q.WhereEq(column, *team)
}

// scopeQuery adds the team condition of a scope on a pivot column. ok is false
// when the scope matches nothing.
func (s *Store) scopeQuery(q *db.Query, alias string, scope core.TeamScope) (*db.Query, bool) {
	if scope.Kind == core.ScopeUnknown {
		return q, false
	}
	if !s.settings.Teams {
		return q, true
	}
	column := alias + "." + s.settings.ForeignKeys.Team
	switch scope.Kind {
	case core.ScopeNoTeam:
		return q.WhereNull(column), true
	case core.ScopeTeam:
		return q.WhereEq(column, scope.Team), true
	}
	return q, true
}

func (s *Store) subject(q *db.Query, alias string, sub core.Subject) *db.Query {
	return q.WhereEq(alias+"."+s.settings.ForeignKeys.User, sub.ID).WhereEq(alias+".user_type", sub.Type)
}

func (s *Store) pivotRow(kind core.Kind, sub core.Subject, id int64, team *int64) *db.Query {
	table, key := s.pivot(kind)
	k := s.settings.ForeignKeys
	q := db.Table(table).WhereEq(k.User, sub.ID).WhereEq("user_type", sub.Type).WhereEq(key, id)
	if s.settings.Teams {
		q = whereTeam(q, k.Team, team)
	}
	return q
}

func (s *Store) pivotRows(kind core.Kind, sub core.Subject, team *int64) *db.Query {
	table, _ := s.pivot(kind)
	k := s.settings.ForeignKeys
	q := db.Table(table).WhereEq(k.User, sub.ID).WhereEq("user_type", sub.Type)
	if s.settings.Teams {
		q = whereTeam(q, k.Team, team)
	}
	return q
}

func sortedUnique(ids []int64) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// FindID implements core.Store.
func (s *Store) FindID(ctx context.Context, kind core.Kind, name string) (int64, bool, error) {
	ids, err := db.Table(s.table(kind)).WhereEq("name", name).Limit(1).Pluck[int64](ctx, "id")
	if err != nil || len(ids) == 0 {
		return 0, false, err
	}
	return ids[0], true, nil
}

// Assignments implements core.Store.
func (s *Store) Assignments(ctx context.Context, sub core.Subject) (core.StoredAssignments, error) {
	k := s.settings.ForeignKeys
	var out core.StoredAssignments

	roles := db.Table(s.settings.Tables.RoleUser+" as ru").WhereEq("ru."+k.User, sub.ID).WhereEq("ru.user_type", sub.Type)
	if s.settings.Teams {
		roles = roles.Select("ru."+k.Role+" as id", "ru."+k.Team+" as team")
	} else {
		roles = roles.Select("ru." + k.Role + " as id")
	}
	roleRows, err := roles.Get[idTeamRow](ctx)
	if err != nil {
		return out, err
	}
	for _, r := range roleRows {
		out.Roles = append(out.Roles, core.RoleAssignment{ID: r.ID, Team: r.Team})
	}

	perms := db.Table(s.settings.Tables.PermissionUser+" as pu").
		Join(s.settings.Tables.Permissions+" as p", "p.id", "=", "pu."+k.Permission).
		WhereEq("pu."+k.User, sub.ID).WhereEq("pu.user_type", sub.Type)
	if s.settings.Teams {
		perms = perms.Select("p.name as name", "pu."+k.Team+" as team")
	} else {
		perms = perms.Select("p.name as name")
	}
	permRows, err := perms.Get[nameTeamRow](ctx)
	if err != nil {
		return out, err
	}
	for _, p := range permRows {
		out.Permissions = append(out.Permissions, core.PermissionAssignment{Name: p.Name, Team: p.Team})
	}
	return out, nil
}

// RolesData implements core.Store.
func (s *Store) RolesData(ctx context.Context, ids []int64) (map[int64]core.RoleData, error) {
	out := map[int64]core.RoleData{}
	if len(ids) == 0 {
		return out, nil
	}
	k := s.settings.ForeignKeys
	roles, err := db.Table(s.settings.Tables.Roles).WhereIn("id", ids).Select("id as key", "name").Get[keyNameRow](ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range roles {
		out[r.Key] = core.RoleData{Name: r.Name, Exists: true}
	}
	granted, err := db.Table(s.settings.Tables.PermissionRole+" as pr").
		Join(s.settings.Tables.Permissions+" as p", "p.id", "=", "pr."+k.Permission).
		WhereIn("pr."+k.Role, ids).
		Select("pr."+k.Role+" as key", "p.name as name").
		Get[keyNameRow](ctx)
	if err != nil {
		return nil, err
	}
	for _, g := range granted {
		if data, ok := out[g.Key]; ok {
			data.Permissions = append(data.Permissions, g.Name)
			out[g.Key] = data
		}
	}
	return out, nil
}

func (s *Store) values(sub core.Subject, key string, id int64, team *int64) db.Values {
	k := s.settings.ForeignKeys
	v := db.Values{k.User: sub.ID, "user_type": sub.Type, key: id}
	if s.settings.Teams {
		v[k.Team] = team
	}
	return v
}

// Attach implements core.Store.
func (s *Store) Attach(ctx context.Context, sub core.Subject, kind core.Kind, id int64, team *int64) (bool, error) {
	exists, err := s.pivotRow(kind, sub, id, team).Exists(ctx)
	if err != nil || exists {
		return false, err
	}
	table, key := s.pivot(kind)
	if err := db.Table(table).Insert(ctx, s.values(sub, key, id, team)); err != nil {
		return false, err
	}
	return true, nil
}

// Detach implements core.Store.
func (s *Store) Detach(ctx context.Context, sub core.Subject, kind core.Kind, id int64, team *int64) (bool, error) {
	n, err := s.pivotRow(kind, sub, id, team).Delete(ctx)
	return n > 0, err
}

// Sync implements core.Store.
func (s *Store) Sync(ctx context.Context, sub core.Subject, kind core.Kind, ids []int64, team *int64, detaching bool) (core.SyncChanges, error) {
	table, key := s.pivot(kind)
	return db.TransactionValue(ctx, func(ctx context.Context) (core.SyncChanges, error) {
		var changes core.SyncChanges
		current, err := s.pivotRows(kind, sub, team).Pluck[int64](ctx, key)
		if err != nil {
			return changes, err
		}
		have := map[int64]bool{}
		for _, id := range current {
			have[id] = true
		}
		want := map[int64]bool{}
		for _, id := range ids {
			want[id] = true
		}
		if detaching {
			for _, id := range sortedUnique(current) {
				if !want[id] {
					changes.Detached = append(changes.Detached, id)
				}
			}
			if len(changes.Detached) > 0 {
				if _, err := s.pivotRows(kind, sub, team).WhereIn(key, changes.Detached).Delete(ctx); err != nil {
					return changes, err
				}
			}
		}
		added := map[int64]bool{}
		for _, id := range ids {
			if have[id] || added[id] {
				continue
			}
			added[id] = true
			if err := db.Table(table).Insert(ctx, s.values(sub, key, id, team)); err != nil {
				return changes, err
			}
			changes.Attached = append(changes.Attached, id)
		}
		return changes, nil
	})
}

// RoleAttach implements core.Store.
func (s *Store) RoleAttach(ctx context.Context, role, permission int64) (bool, error) {
	k := s.settings.ForeignKeys
	pair := db.Table(s.settings.Tables.PermissionRole).WhereEq(k.Role, role).WhereEq(k.Permission, permission)
	exists, err := pair.Exists(ctx)
	if err != nil || exists {
		return false, err
	}
	err = db.Table(s.settings.Tables.PermissionRole).Insert(ctx, db.Values{k.Role: role, k.Permission: permission})
	return err == nil, err
}

// RoleDetach implements core.Store.
func (s *Store) RoleDetach(ctx context.Context, role, permission int64) (bool, error) {
	k := s.settings.ForeignKeys
	n, err := db.Table(s.settings.Tables.PermissionRole).WhereEq(k.Role, role).WhereEq(k.Permission, permission).Delete(ctx)
	return n > 0, err
}

// RoleSync implements core.Store.
func (s *Store) RoleSync(ctx context.Context, role int64, ids []int64) (core.SyncChanges, error) {
	k := s.settings.ForeignKeys
	table := s.settings.Tables.PermissionRole
	return db.TransactionValue(ctx, func(ctx context.Context) (core.SyncChanges, error) {
		var changes core.SyncChanges
		current, err := db.Table(table).WhereEq(k.Role, role).Pluck[int64](ctx, k.Permission)
		if err != nil {
			return changes, err
		}
		have, want := map[int64]bool{}, map[int64]bool{}
		for _, id := range current {
			have[id] = true
		}
		for _, id := range ids {
			want[id] = true
		}
		for _, id := range sortedUnique(current) {
			if !want[id] {
				changes.Detached = append(changes.Detached, id)
			}
		}
		if len(changes.Detached) > 0 {
			if _, err := db.Table(table).WhereEq(k.Role, role).WhereIn(k.Permission, changes.Detached).Delete(ctx); err != nil {
				return changes, err
			}
		}
		added := map[int64]bool{}
		for _, id := range ids {
			if have[id] || added[id] {
				continue
			}
			added[id] = true
			if err := db.Table(table).Insert(ctx, db.Values{k.Role: role, k.Permission: id}); err != nil {
				return changes, err
			}
			changes.Attached = append(changes.Attached, id)
		}
		return changes, nil
	})
}

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// Create implements core.Store.
func (s *Store) Create(ctx context.Context, kind core.Kind, r core.NewRecord) (core.Record, error) {
	if len(trim(r.Name)) == 0 {
		return core.Record{}, core.ErrInvalidName
	}
	if _, found, err := s.FindID(ctx, kind, r.Name); err != nil {
		return core.Record{}, err
	} else if found {
		return core.Record{}, fmt.Errorf("%w: a %s named [%s] already exists", core.ErrDuplicate, kind, r.Name)
	}
	now := time.Now().UTC()
	id, err := db.Table(s.table(kind)).InsertGetID(ctx, db.Values{
		"name": r.Name, "display_name": nullable(r.DisplayName), "description": nullable(r.Description),
		"created_at": now, "updated_at": now,
	})
	if err != nil {
		return core.Record{}, err
	}
	rec, _, err := s.Find(ctx, kind, id)
	return rec, err
}

func trim(v string) string {
	out := []rune(v)
	start, end := 0, len(out)
	for start < end && (out[start] == ' ' || out[start] == '\t' || out[start] == '\n') {
		start++
	}
	for end > start && (out[end-1] == ' ' || out[end-1] == '\t' || out[end-1] == '\n') {
		end--
	}
	return string(out[start:end])
}

// Update implements core.Store.
func (s *Store) Update(ctx context.Context, kind core.Kind, id int64, r core.NewRecord) (core.Record, error) {
	if len(trim(r.Name)) == 0 {
		return core.Record{}, core.ErrInvalidName
	}
	if other, found, err := s.FindID(ctx, kind, r.Name); err != nil {
		return core.Record{}, err
	} else if found && other != id {
		return core.Record{}, fmt.Errorf("%w: a %s named [%s] already exists", core.ErrDuplicate, kind, r.Name)
	}
	n, err := db.Table(s.table(kind)).WhereEq("id", id).Update(ctx, db.Values{
		"name": r.Name, "display_name": nullable(r.DisplayName), "description": nullable(r.Description), "updated_at": time.Now().UTC(),
	})
	if err != nil {
		return core.Record{}, err
	}
	if n == 0 {
		return core.Record{}, fmt.Errorf("%w: no %s found for [%d]", core.ErrNotFound, kind, id)
	}
	rec, _, err := s.Find(ctx, kind, id)
	return rec, err
}

// Delete implements core.Store.
func (s *Store) Delete(ctx context.Context, kind core.Kind, id int64) (bool, error) {
	k, t := s.settings.ForeignKeys, s.settings.Tables
	return db.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		// The migration's foreign keys cascade, but a database without them must not keep
		// orphans, so the assignments are removed explicitly.
		var steps []*db.Query
		switch kind {
		case core.KindRole:
			steps = []*db.Query{db.Table(t.RoleUser).WhereEq(k.Role, id), db.Table(t.PermissionRole).WhereEq(k.Role, id)}
		case core.KindPermission:
			steps = []*db.Query{db.Table(t.PermissionUser).WhereEq(k.Permission, id), db.Table(t.PermissionRole).WhereEq(k.Permission, id)}
		case core.KindTeam:
			if s.settings.Teams {
				steps = []*db.Query{db.Table(t.RoleUser).WhereEq(k.Team, id), db.Table(t.PermissionUser).WhereEq(k.Team, id)}
			}
		}
		for _, step := range steps {
			if _, err := step.Delete(ctx); err != nil {
				return false, err
			}
		}
		n, err := db.Table(s.table(kind)).WhereEq("id", id).Delete(ctx)
		return n > 0, err
	})
}

// Find implements core.Store.
func (s *Store) Find(ctx context.Context, kind core.Kind, id int64) (core.Record, bool, error) {
	rows, err := db.Table(s.table(kind)).WhereEq("id", id).Select(recordColumns...).Limit(1).Get[recordRow](ctx)
	if err != nil || len(rows) == 0 {
		return core.Record{}, false, err
	}
	return rows[0].record(), true, nil
}

// FindByName implements core.Store.
func (s *Store) FindByName(ctx context.Context, kind core.Kind, name string) (core.Record, bool, error) {
	rows, err := db.Table(s.table(kind)).WhereEq("name", name).Select(recordColumns...).Limit(1).Get[recordRow](ctx)
	if err != nil || len(rows) == 0 {
		return core.Record{}, false, err
	}
	return rows[0].record(), true, nil
}

// All implements core.Store.
func (s *Store) All(ctx context.Context, kind core.Kind) ([]core.Record, error) {
	rows, err := db.Table(s.table(kind)).Select(recordColumns...).OrderBy("id").Get[recordRow](ctx)
	if err != nil {
		return nil, err
	}
	return records(rows), nil
}

func records(rows []recordRow) []core.Record {
	out := make([]core.Record, len(rows))
	for i, r := range rows {
		out[i] = r.record()
	}
	return out
}

// Dependents implements core.Store.
func (s *Store) Dependents(ctx context.Context, kind core.Kind, id int64) (core.Dependents, error) {
	k, t := s.settings.ForeignKeys, s.settings.Tables
	var d core.Dependents
	seen := map[core.Subject]bool{}
	collect := func(q *db.Query) error {
		rows, err := q.Select(k.User+" as a", "user_type as b").Get[pairRow](ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			sub := core.Subject{Type: r.B, ID: r.A}
			if !seen[sub] {
				seen[sub] = true
				d.Subjects = append(d.Subjects, sub)
			}
		}
		return nil
	}
	switch kind {
	case core.KindRole:
		if err := collect(db.Table(t.RoleUser).WhereEq(k.Role, id)); err != nil {
			return d, err
		}
	case core.KindPermission:
		if err := collect(db.Table(t.PermissionUser).WhereEq(k.Permission, id)); err != nil {
			return d, err
		}
		roles, err := db.Table(t.PermissionRole).WhereEq(k.Permission, id).Pluck[int64](ctx, k.Role)
		if err != nil {
			return d, err
		}
		d.Roles = roles
		if len(roles) > 0 {
			if err := collect(db.Table(t.RoleUser).WhereIn(k.Role, roles)); err != nil {
				return d, err
			}
		}
	case core.KindTeam:
		if s.settings.Teams {
			for _, table := range []string{t.RoleUser, t.PermissionUser} {
				if err := collect(db.Table(table).WhereEq(k.Team, id)); err != nil {
					return d, err
				}
			}
		}
	}
	return d, nil
}

// RolePermissions implements core.Store.
func (s *Store) RolePermissions(ctx context.Context, role int64) ([]core.Record, error) {
	k := s.settings.ForeignKeys
	rows, err := db.Table(s.settings.Tables.PermissionRole+" as pr").
		Join(s.settings.Tables.Permissions+" as p", "p.id", "=", "pr."+k.Permission).
		WhereEq("pr."+k.Role, role).
		Select(qualified("p", recordColumns)...).OrderBy("p.id").Get[recordRow](ctx)
	if err != nil {
		return nil, err
	}
	return records(rows), nil
}

// AllPermissions implements core.Store.
func (s *Store) AllPermissions(ctx context.Context, sub core.Subject, scope core.TeamScope) ([]core.Record, error) {
	k, t := s.settings.ForeignKeys, s.settings.Tables
	direct := db.Table(t.PermissionUser+" as pu").
		Join(t.Permissions+" as p", "p.id", "=", "pu."+k.Permission)
	direct = s.subject(direct, "pu", sub)
	direct, ok := s.scopeQuery(direct, "pu", scope)
	if !ok {
		return nil, nil
	}
	directRows, err := direct.Select(qualified("p", recordColumns)...).OrderBy("p.id").Get[recordRow](ctx)
	if err != nil {
		return nil, err
	}
	through := db.Table(t.RoleUser+" as ru").
		Join(t.PermissionRole+" as pr", "pr."+k.Role, "=", "ru."+k.Role).
		Join(t.Permissions+" as p", "p.id", "=", "pr."+k.Permission)
	through = s.subject(through, "ru", sub)
	through, _ = s.scopeQuery(through, "ru", scope)
	throughRows, err := through.Select(qualified("p", recordColumns)...).OrderBy("p.id").Get[recordRow](ctx)
	if err != nil {
		return nil, err
	}
	var out []core.Record
	seen := map[int64]bool{}
	for _, row := range append(directRows, throughRows...) {
		if !seen[row.ID] {
			seen[row.ID] = true
			out = append(out, row.record())
		}
	}
	return out, nil
}

// TeamsOf implements core.Store.
func (s *Store) TeamsOf(ctx context.Context, sub core.Subject) ([]core.Record, error) {
	k, t := s.settings.ForeignKeys, s.settings.Tables
	var out []core.Record
	seen := map[int64]bool{}
	for _, table := range []string{t.RoleUser, t.PermissionUser} {
		q := db.Table(table+" as pivot").Join(t.Teams+" as t", "t.id", "=", "pivot."+k.Team)
		rows, err := s.subject(q, "pivot", sub).Select(qualified("t", recordColumns)...).OrderBy("t.id").Get[recordRow](ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if !seen[row.ID] {
				seen[row.ID] = true
				out = append(out, row.record())
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// SubjectsWithRole implements core.Store.
func (s *Store) SubjectsWithRole(ctx context.Context, userType string, names []string, scope core.TeamScope) ([]int64, error) {
	k, t := s.settings.ForeignKeys, s.settings.Tables
	q := db.Table(t.RoleUser+" as ru").Join(t.Roles+" as r", "r.id", "=", "ru."+k.Role).
		WhereEq("ru.user_type", userType).WhereIn("r.name", names)
	q, ok := s.scopeQuery(q, "ru", scope)
	if !ok {
		return nil, nil
	}
	ids, err := q.Pluck[int64](ctx, "ru."+k.User)
	return sortedUnique(ids), err
}

// SubjectsWithPermission implements core.Store.
func (s *Store) SubjectsWithPermission(ctx context.Context, userType string, names []string, scope core.TeamScope) ([]int64, error) {
	k, t := s.settings.ForeignKeys, s.settings.Tables
	direct := db.Table(t.PermissionUser+" as pu").Join(t.Permissions+" as p", "p.id", "=", "pu."+k.Permission).
		WhereEq("pu.user_type", userType).WhereIn("p.name", names)
	direct, ok := s.scopeQuery(direct, "pu", scope)
	if !ok {
		return nil, nil
	}
	a, err := direct.Pluck[int64](ctx, "pu."+k.User)
	if err != nil {
		return nil, err
	}
	through := db.Table(t.RoleUser+" as ru").
		Join(t.PermissionRole+" as pr", "pr."+k.Role, "=", "ru."+k.Role).
		Join(t.Permissions+" as p", "p.id", "=", "pr."+k.Permission).
		WhereEq("ru.user_type", userType).WhereIn("p.name", names)
	through, _ = s.scopeQuery(through, "ru", scope)
	b, err := through.Pluck[int64](ctx, "ru."+k.User)
	return sortedUnique(append(a, b...)), err
}

// SubjectsWithoutRoles implements core.Store.
func (s *Store) SubjectsWithoutRoles(ctx context.Context, userType string, candidates []int64) ([]int64, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	k := s.settings.ForeignKeys
	with, err := db.Table(s.settings.Tables.RoleUser).WhereEq("user_type", userType).WhereIn(k.User, candidates).Pluck[int64](ctx, k.User)
	if err != nil {
		return nil, err
	}
	return without(candidates, with), nil
}

// SubjectsWithoutPermissions implements core.Store.
func (s *Store) SubjectsWithoutPermissions(ctx context.Context, userType string, candidates []int64) ([]int64, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	k, t := s.settings.ForeignKeys, s.settings.Tables
	a, err := db.Table(t.PermissionUser).WhereEq("user_type", userType).WhereIn(k.User, candidates).Pluck[int64](ctx, k.User)
	if err != nil {
		return nil, err
	}
	b, err := db.Table(t.RoleUser+" as ru").Join(t.PermissionRole+" as pr", "pr."+k.Role, "=", "ru."+k.Role).
		WhereEq("ru.user_type", userType).WhereIn("ru."+k.User, candidates).Pluck[int64](ctx, "ru."+k.User)
	if err != nil {
		return nil, err
	}
	return without(candidates, append(a, b...)), nil
}

func without(candidates, with []int64) []int64 {
	have := map[int64]bool{}
	for _, id := range with {
		have[id] = true
	}
	var out []int64
	for _, id := range candidates {
		if !have[id] {
			out = append(out, id)
		}
	}
	return out
}

// Truncate implements core.Store.
func (s *Store) Truncate(ctx context.Context, records bool) error {
	t := s.settings.Tables
	return db.Transaction(ctx, func(ctx context.Context) error {
		tables := []string{t.PermissionRole, t.PermissionUser, t.RoleUser}
		if records {
			tables = append(tables, t.Roles, t.Permissions)
		}
		for _, table := range tables {
			if _, err := db.Table(table).Delete(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}

// CacheGet implements core.Cache.
func (s *Store) CacheGet(ctx context.Context, keys []string) ([]*string, error) {
	found, err := cache.Many[string](ctx, keys...)
	if err != nil {
		return nil, err
	}
	out := make([]*string, len(keys))
	for i, key := range keys {
		if v, ok := found[key]; ok {
			v := v
			out[i] = &v
		}
	}
	return out, nil
}

// CachePut implements core.Cache.
func (s *Store) CachePut(ctx context.Context, entries map[string]string, ttlSeconds int) error {
	values := make(map[string]any, len(entries))
	for k, v := range entries {
		values[k] = v
	}
	return cache.PutMany(ctx, values, time.Duration(ttlSeconds)*time.Second)
}

// CacheForget implements core.Cache.
func (s *Store) CacheForget(ctx context.Context, key string) error {
	return cache.Forget(ctx, key)
}

// Dispatch implements core.Dispatcher: the events go to the framework's
// dispatcher, so listeners registered with event.Listen receive them.
func (s *Store) Dispatch(ctx context.Context, e any) error {
	return event.Dispatch(ctx, e)
}

var (
	_ core.Store      = (*Store)(nil)
	_ core.Cache      = (*Store)(nil)
	_ core.Dispatcher = (*Store)(nil)
)
