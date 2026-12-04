package bouncer

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/bouncer"
	"go.laravel.com/db"
)

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// SQLStore is a [core.Store] over go.laravel.com/db with the four tables of the
// PHP package: abilities, roles, assigned_roles and permissions.
type SQLStore struct {
	tables       core.Tables
	entityTables map[string]string
	connection   string
}

// NewSQLStore returns a store for the table names. Names must be plain
// identifiers, because they are written into SQL.
func NewSQLStore(t core.Tables) (*SQLStore, error) {
	for _, name := range []string{t.Abilities, t.Roles, t.AssignedRoles, t.Permissions} {
		if !identifier.MatchString(name) {
			return nil, fmt.Errorf("bouncer: %q is not a valid table name", name)
		}
	}
	return &SQLStore{tables: t, entityTables: map[string]string{}}, nil
}

// WithEntityTable says which table holds the records of a model kind, for the
// orphan check of [SQLStore.Lookup].
func (s *SQLStore) WithEntityTable(kind, table string) error {
	if !identifier.MatchString(table) {
		return fmt.Errorf("bouncer: %q is not a valid table name", table)
	}
	s.entityTables[kind] = table
	return nil
}

func (s *SQLStore) ctx(ctx context.Context) context.Context {
	if s.connection != "" {
		return db.Connection(ctx, s.connection)
	}
	return ctx
}

type abilityRow struct {
	ID         int64   `db:"id"`
	Name       string  `db:"name"`
	Title      *string `db:"title"`
	EntityID   *int64  `db:"entity_id"`
	EntityType *string `db:"entity_type"`
	OnlyOwned  bool    `db:"only_owned"`
	Options    *string `db:"options"`
	Scope      *int64  `db:"scope"`
}

const abilityColumns = "id, name, title, entity_id, entity_type, only_owned, options, scope"

func (r abilityRow) ability() core.Ability {
	a := core.Ability{ID: r.ID, Name: r.Name, EntityID: r.EntityID, EntityType: r.EntityType, OnlyOwned: r.OnlyOwned, Scope: r.Scope}
	if r.Title != nil {
		a.Title = *r.Title
	}
	if r.Options != nil && *r.Options != "" {
		_ = json.Unmarshal([]byte(*r.Options), &a.Options)
	}
	return a
}

type roleRow struct {
	ID    int64   `db:"id"`
	Name  string  `db:"name"`
	Title *string `db:"title"`
	Scope *int64  `db:"scope"`
}

func (r roleRow) role() core.Role {
	role := core.Role{ID: r.ID, Name: r.Name, Scope: r.Scope}
	if r.Title != nil {
		role.Title = *r.Title
	}
	return role
}

// visible is the SQL for rows visible in the scope.
func visible(sc core.Scope, column string) (string, []any) {
	if id, ok := sc.Get(); ok {
		return "(" + column + " is null or " + column + " = ?)", []any{id}
	}
	return column + " is null", nil
}

func modelVisible(sc core.Scope, column string) (string, []any) {
	if sc.IsOnlyRelations() {
		return "1 = 1", nil
	}
	return visible(sc, column)
}

// in builds "column in (?, ?)" for a non-empty list, "1 = 0" for an empty one.
func in[T any](column string, values []T) (string, []any) {
	if len(values) == 0 {
		return "1 = 0", nil
	}
	args := make([]any, len(values))
	for i, v := range values {
		args[i] = v
	}
	return column + " in (" + strings.TrimSuffix(strings.Repeat("?, ", len(values)), ", ") + ")", args
}

type clause struct {
	sql  string
	args []any
}

func join(cs ...clause) (string, []any) {
	var sql []string
	var args []any
	for _, c := range cs {
		sql = append(sql, c.sql)
		args = append(args, c.args...)
	}
	return strings.Join(sql, " and "), args
}

func cl(sql string, args ...any) clause { return clause{sql, args} }

func inClause[T any](column string, values []T) clause {
	sql, args := in(column, values)
	return clause{sql, args}
}

func visClause(sc core.Scope, column string) clause {
	sql, args := visible(sc, column)
	return clause{sql, args}
}

func modelClause(sc core.Scope, column string) clause {
	sql, args := modelVisible(sc, column)
	return clause{sql, args}
}

func holderClause(h core.Holder) clause {
	if h.Everyone {
		return cl("entity_id is null")
	}
	return cl("entity_id = ? and entity_type = ?", h.Entity.ID, h.Entity.Kind)
}

func (s *SQLStore) abilities(ctx context.Context, where string, args []any) ([]core.Ability, error) {
	rows, err := db.Select[abilityRow](s.ctx(ctx), "select "+abilityColumns+" from "+s.tables.Abilities+" where "+where+" order by id", args...)
	if err != nil {
		return nil, err
	}
	out := make([]core.Ability, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ability())
	}
	return out, nil
}

func (s *SQLStore) roles(ctx context.Context, where string, args []any) ([]core.Role, error) {
	rows, err := db.Select[roleRow](s.ctx(ctx), "select id, name, title, scope from "+s.tables.Roles+" where "+where+" order by id", args...)
	if err != nil {
		return nil, err
	}
	out := make([]core.Role, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.role())
	}
	return out, nil
}

func (s *SQLStore) exec(ctx context.Context, sql string, args ...any) (int64, error) {
	res, err := db.Exec(s.ctx(ctx), sql, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// FindAbility implements [core.Store].
func (s *SQLStore) FindAbility(ctx context.Context, sc core.Scope, spec core.AbilitySpec) (*core.Ability, error) {
	cs := []clause{modelClause(sc, "scope"), cl("name = ?", spec.Name), cl("only_owned = ?", spec.OnlyOwned)}
	if spec.EntityType != nil {
		cs = append(cs, cl("entity_type = ?", *spec.EntityType))
	} else {
		cs = append(cs, cl("entity_type is null"))
	}
	if spec.EntityID != nil {
		cs = append(cs, cl("entity_id = ?", *spec.EntityID))
	} else {
		cs = append(cs, cl("entity_id is null"))
	}
	where, args := join(cs...)
	found, err := s.abilities(ctx, where, args)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// FindSimpleAbilities implements [core.Store].
func (s *SQLStore) FindSimpleAbilities(ctx context.Context, sc core.Scope, names []string) ([]core.Ability, error) {
	where, args := join(modelClause(sc, "scope"), cl("entity_type is null"), inClause("name", names))
	return s.abilities(ctx, where, args)
}

// InsertAbility implements [core.Store].
func (s *SQLStore) InsertAbility(ctx context.Context, sc core.Scope, n core.NewAbility) (core.Ability, error) {
	now := time.Now().UTC()
	values := db.Values{"name": n.Name, "title": n.Title, "entity_id": n.EntityID, "entity_type": n.EntityType,
		"only_owned": n.OnlyOwned, "scope": sc.ModelScope(), "created_at": now, "updated_at": now}
	if len(n.Options) > 0 {
		b, err := json.Marshal(n.Options)
		if err != nil {
			return core.Ability{}, err
		}
		values["options"] = string(b)
	}
	id, err := db.Table(s.tables.Abilities).InsertGetID(s.ctx(ctx), values)
	if err != nil {
		return core.Ability{}, err
	}
	return core.Ability{ID: id, Name: n.Name, Title: n.Title, EntityID: n.EntityID, EntityType: n.EntityType,
		OnlyOwned: n.OnlyOwned, Options: n.Options, Scope: sc.ModelScope()}, nil
}

// AbilitiesByIDs implements [core.Store].
func (s *SQLStore) AbilitiesByIDs(ctx context.Context, sc core.Scope, ids []int64) ([]core.Ability, error) {
	where, args := join(modelClause(sc, "scope"), inClause("id", ids))
	return s.abilities(ctx, where, args)
}

// AllAbilities implements [core.Store].
func (s *SQLStore) AllAbilities(ctx context.Context, sc core.Scope) ([]core.Ability, error) {
	where, args := join(modelClause(sc, "scope"))
	return s.abilities(ctx, where, args)
}

// UpdateAbility implements [core.Store].
func (s *SQLStore) UpdateAbility(ctx context.Context, a core.Ability) error {
	var options any
	if len(a.Options) > 0 {
		b, err := json.Marshal(a.Options)
		if err != nil {
			return err
		}
		options = string(b)
	}
	_, err := s.exec(ctx, "update "+s.tables.Abilities+" set name = ?, title = ?, only_owned = ?, options = ?, updated_at = ? where id = ?",
		a.Name, a.Title, a.OnlyOwned, options, time.Now().UTC(), a.ID)
	return err
}

// DeleteAbilities implements [core.Store].
func (s *SQLStore) DeleteAbilities(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	var n int64
	err := db.Transaction(s.ctx(ctx), func(ctx context.Context) error {
		where, args := in("ability_id", ids)
		if _, err := s.exec(ctx, "delete from "+s.tables.Permissions+" where "+where, args...); err != nil {
			return err
		}
		where, args = in("id", ids)
		var err error
		n, err = s.exec(ctx, "delete from "+s.tables.Abilities+" where "+where, args...)
		return err
	})
	return n, err
}

// FindRoles implements [core.Store].
func (s *SQLStore) FindRoles(ctx context.Context, sc core.Scope, names []string, ids []int64) ([]core.Role, error) {
	if len(names) == 0 && len(ids) == 0 {
		return nil, nil
	}
	n, na := in("name", names)
	i, ia := in("id", ids)
	m := modelClause(sc, "scope")
	return s.roles(ctx, m.sql+" and ("+n+" or "+i+")", append(append(m.args, na...), ia...))
}

// AllRoles implements [core.Store].
func (s *SQLStore) AllRoles(ctx context.Context, sc core.Scope) ([]core.Role, error) {
	where, args := join(modelClause(sc, "scope"))
	return s.roles(ctx, where, args)
}

// InsertRole implements [core.Store].
func (s *SQLStore) InsertRole(ctx context.Context, sc core.Scope, name, title string) (core.Role, error) {
	now := time.Now().UTC()
	id, err := db.Table(s.tables.Roles).InsertGetID(s.ctx(ctx), db.Values{"name": name, "title": title, "scope": sc.ModelScope(), "created_at": now, "updated_at": now})
	if err != nil {
		if db.IsUniqueViolation(err) {
			return core.Role{}, core.ErrRoleExists
		}
		return core.Role{}, err
	}
	return core.Role{ID: id, Name: name, Title: title, Scope: sc.ModelScope()}, nil
}

// DeleteRole implements [core.Store].
func (s *SQLStore) DeleteRole(ctx context.Context, id int64) error {
	return db.Transaction(s.ctx(ctx), func(ctx context.Context) error {
		if _, err := s.exec(ctx, "delete from "+s.tables.Permissions+" where entity_type = ? and entity_id = ?", core.RoleKind, id); err != nil {
			return err
		}
		if _, err := s.exec(ctx, "delete from "+s.tables.AssignedRoles+" where role_id = ?", id); err != nil {
			return err
		}
		_, err := s.exec(ctx, "delete from "+s.tables.Roles+" where id = ?", id)
		return err
	})
}

func (s *SQLStore) visibleRoleIDs(ctx context.Context, sc core.Scope, a core.Entity) ([]int64, error) {
	if !a.HasID {
		return nil, nil
	}
	where, args := join(cl("entity_id = ? and entity_type = ?", a.ID, a.Kind), visClause(sc, "scope"))
	assigned, err := db.Select[int64](s.ctx(ctx), "select role_id from "+s.tables.AssignedRoles+" where "+where, args...)
	if err != nil || len(assigned) == 0 {
		return nil, err
	}
	where, args = join(modelClause(sc, "scope"), inClause("id", assigned))
	return db.Select[int64](s.ctx(ctx), "select id from "+s.tables.Roles+" where "+where, args...)
}

// RolesOf implements [core.Store].
func (s *SQLStore) RolesOf(ctx context.Context, sc core.Scope, a core.Entity) ([]core.Role, error) {
	ids, err := s.visibleRoleIDs(ctx, sc, a)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	where, args := join(modelClause(sc, "scope"), inClause("id", ids))
	return s.roles(ctx, where, args)
}

// AttachRoles implements [core.Store].
func (s *SQLStore) AttachRoles(ctx context.Context, sc core.Scope, roleIDs []int64, authorities []core.Entity) error {
	attach := sc.AttachScope(false)
	return db.Transaction(s.ctx(ctx), func(ctx context.Context) error {
		for _, a := range authorities {
			if !a.HasID {
				return fmt.Errorf("%w (kind %q)", core.ErrNoID, a.Kind)
			}
			where, args := join(cl("entity_id = ? and entity_type = ?", a.ID, a.Kind), inClause("role_id", roleIDs), visClause(sc, "scope"))
			existing, err := db.Select[int64](ctx, "select role_id from "+s.tables.AssignedRoles+" where "+where, args...)
			if err != nil {
				return err
			}
			have := map[int64]bool{}
			for _, id := range existing {
				have[id] = true
			}
			for _, rid := range roleIDs {
				if have[rid] {
					continue
				}
				if _, err := db.Table(s.tables.AssignedRoles).InsertGetID(ctx, db.Values{"role_id": rid, "entity_id": a.ID, "entity_type": a.Kind, "scope": attach}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// DetachRoles implements [core.Store].
func (s *SQLStore) DetachRoles(ctx context.Context, sc core.Scope, roleIDs []int64, authorities []core.Entity) (int64, error) {
	attach := sc.AttachScope(false)
	var total int64
	for _, a := range authorities {
		if !a.HasID {
			continue
		}
		cs := []clause{inClause("role_id", roleIDs), cl("entity_id = ? and entity_type = ?", a.ID, a.Kind)}
		if attach != nil {
			cs = append(cs, cl("scope = ?", *attach))
		}
		where, args := join(cs...)
		n, err := s.exec(ctx, "delete from "+s.tables.AssignedRoles+" where "+where, args...)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

type pair struct {
	EntityID int64 `db:"entity_id"`
	RoleID   int64 `db:"role_id"`
}

// CountRolesByAuthority implements [core.Store].
func (s *SQLStore) CountRolesByAuthority(ctx context.Context, sc core.Scope, kind string, names []string) (map[int64]int, error) {
	where, args := join(modelClause(sc, "scope"), inClause("name", names))
	roleIDs, err := db.Select[int64](s.ctx(ctx), "select id from "+s.tables.Roles+" where "+where, args...)
	if err != nil {
		return nil, err
	}
	where, args = join(cl("entity_type = ?", kind), inClause("role_id", roleIDs), visClause(sc, "scope"))
	rows, err := db.Select[pair](s.ctx(ctx), "select entity_id, role_id from "+s.tables.AssignedRoles+" where "+where, args...)
	if err != nil {
		return nil, err
	}
	sets := map[int64]map[int64]bool{}
	for _, r := range rows {
		if sets[r.EntityID] == nil {
			sets[r.EntityID] = map[int64]bool{}
		}
		sets[r.EntityID][r.RoleID] = true
	}
	out := map[int64]int{}
	for id, set := range sets {
		out[id] = len(set)
	}
	return out, nil
}

// AuthoritiesWithRoles implements [core.Store].
func (s *SQLStore) AuthoritiesWithRoles(ctx context.Context, sc core.Scope, kind string, roleIDs []int64) ([]int64, error) {
	where, args := join(modelClause(sc, "scope"), inClause("id", roleIDs))
	visibleRoles, err := db.Select[int64](s.ctx(ctx), "select id from "+s.tables.Roles+" where "+where, args...)
	if err != nil {
		return nil, err
	}
	where, args = join(cl("entity_type = ?", kind), inClause("role_id", visibleRoles), visClause(sc, "scope"))
	ids, err := db.Select[int64](s.ctx(ctx), "select distinct entity_id from "+s.tables.AssignedRoles+" where "+where, args...)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, err
}

// PermissionAbilityIDs implements [core.Store].
func (s *SQLStore) PermissionAbilityIDs(ctx context.Context, sc core.Scope, h core.Holder, ids []int64, forbidden bool) ([]int64, error) {
	where, args := join(holderClause(h), cl("forbidden = ?", forbidden), inClause("ability_id", ids), visClause(sc, "scope"))
	return db.Select[int64](s.ctx(ctx), "select ability_id from "+s.tables.Permissions+" where "+where, args...)
}

// AttachPermissions implements [core.Store].
func (s *SQLStore) AttachPermissions(ctx context.Context, sc core.Scope, h core.Holder, ids []int64, forbidden bool) error {
	attach := sc.AttachScope(h.IsRole())
	if !h.Everyone && !h.Entity.HasID {
		return fmt.Errorf("%w (kind %q)", core.ErrNoID, h.Entity.Kind)
	}
	return db.Transaction(s.ctx(ctx), func(ctx context.Context) error {
		for _, id := range ids {
			values := db.Values{"ability_id": id, "forbidden": forbidden, "scope": attach, "entity_id": nil, "entity_type": nil}
			if !h.Everyone {
				values["entity_id"], values["entity_type"] = h.Entity.ID, h.Entity.Kind
			}
			if _, err := db.Table(s.tables.Permissions).InsertGetID(ctx, values); err != nil {
				return err
			}
		}
		return nil
	})
}

// DetachPermissions implements [core.Store].
func (s *SQLStore) DetachPermissions(ctx context.Context, sc core.Scope, h core.Holder, ids []int64, forbidden *bool) (int64, error) {
	cs := []clause{holderClause(h), inClause("ability_id", ids), visClause(sc, "scope")}
	if forbidden != nil {
		cs = append(cs, cl("forbidden = ?", *forbidden))
	}
	where, args := join(cs...)
	return s.exec(ctx, "delete from "+s.tables.Permissions+" where "+where, args...)
}

// HolderAbilityIDs implements [core.Store].
func (s *SQLStore) HolderAbilityIDs(ctx context.Context, sc core.Scope, h core.Holder, forbidden bool) ([]int64, error) {
	where, args := join(holderClause(h), cl("forbidden = ?", forbidden), visClause(sc, "scope"))
	return db.Select[int64](s.ctx(ctx), "select ability_id from "+s.tables.Permissions+" where "+where, args...)
}

// AbilitiesFor implements [core.Store].
func (s *SQLStore) AbilitiesFor(ctx context.Context, sc core.Scope, a core.Entity, allowed bool) ([]core.Ability, error) {
	roleIDs, err := s.visibleRoleIDs(ctx, sc, a)
	if err != nil {
		return nil, err
	}
	holders := []string{"entity_id is null"}
	var hargs []any
	if len(roleIDs) > 0 {
		sql, args := in("entity_id", roleIDs)
		holders = append(holders, "(entity_type = ? and "+sql+")")
		hargs = append(hargs, append([]any{core.RoleKind}, args...)...)
	}
	if a.HasID {
		holders = append(holders, "(entity_type = ? and entity_id = ?)")
		hargs = append(hargs, a.Kind, a.ID)
	}
	where, args := join(clause{"(" + strings.Join(holders, " or ") + ")", hargs}, cl("forbidden = ?", !allowed), visClause(sc, "scope"))
	ids, err := db.Select[int64](s.ctx(ctx), "select distinct ability_id from "+s.tables.Permissions+" where "+where, args...)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	return s.AbilitiesByIDs(ctx, sc, ids)
}

// UnassignedAbilityIDs implements [core.Store].
func (s *SQLStore) UnassignedAbilityIDs(ctx context.Context) ([]int64, error) {
	return db.Select[int64](s.ctx(ctx), "select id from "+s.tables.Abilities+" where id not in (select ability_id from "+s.tables.Permissions+")")
}

type targetRow struct {
	ID         int64  `db:"id"`
	EntityType string `db:"entity_type"`
	EntityID   int64  `db:"entity_id"`
}

// EntityTargets implements [core.Store].
func (s *SQLStore) EntityTargets(ctx context.Context) ([]core.EntityTarget, error) {
	rows, err := db.Select[targetRow](s.ctx(ctx), "select id, entity_type, entity_id from "+s.tables.Abilities+" where entity_id is not null and entity_type is not null and entity_type <> ?", core.Wildcard)
	out := make([]core.EntityTarget, 0, len(rows))
	for _, r := range rows {
		out = append(out, core.EntityTarget{AbilityID: r.ID, Kind: r.EntityType, ID: r.EntityID})
	}
	return out, err
}

// PurgeAuthority implements [core.Store].
func (s *SQLStore) PurgeAuthority(ctx context.Context, a core.Entity) error {
	if !a.HasID {
		return nil
	}
	return db.Transaction(s.ctx(ctx), func(ctx context.Context) error {
		for _, t := range []string{s.tables.AssignedRoles, s.tables.Permissions} {
			if _, err := s.exec(ctx, "delete from "+t+" where entity_id = ? and entity_type = ?", a.ID, a.Kind); err != nil {
				return err
			}
		}
		return nil
	})
}

// Lookup returns an [core.EntityLookup] over the tables set with WithEntityTable.
// A kind without a table is looked up in a table of the same name.
func (s *SQLStore) Lookup() core.EntityLookup { return sqlLookup{s} }

type sqlLookup struct{ s *SQLStore }

func (l sqlLookup) Existing(ctx context.Context, kind string, ids []int64) (map[int64]bool, error) {
	table := kind
	if t, ok := l.s.entityTables[kind]; ok {
		table = t
	}
	if !identifier.MatchString(table) {
		return nil, fmt.Errorf("bouncer: %q is not a valid table name for kind %q", table, kind)
	}
	where, args := in("id", ids)
	found, err := db.Select[int64](l.s.ctx(ctx), "select id from "+table+" where "+where, args...)
	out := map[int64]bool{}
	for _, id := range found {
		out[id] = true
	}
	return out, err
}
