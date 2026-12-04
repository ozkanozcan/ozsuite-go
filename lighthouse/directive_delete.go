package lighthouse

import (
	"context"
	"time"

	"github.com/vektah/gqlparser/v2/ast"
)

// @delete deletes the models that the arguments identify and returns them: by the query
// constraints of the arguments (@whereKey, @eq, ...) or, without any, by the keys in the first
// argument. Soft deleting models get their deleted_at column set instead. @forceDelete removes
// soft deleted models for good and @restore clears their deleted_at column.
func init() {
	register(&directive{
		name: "delete",
		sdl: `"Delete one or more models."
directive @delete(model: String, scopes: [String!]) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error { return deleteField(b, d, deleteMode) },
	})
	register(&directive{
		name: "forceDelete",
		sdl: `"Permanently remove one or more soft deleted models."
directive @forceDelete(model: String, scopes: [String!]) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error { return deleteField(b, d, forceDeleteMode) },
	})
	register(&directive{
		name: "restore",
		sdl: `"Un-delete one or more soft deleted models."
directive @restore(model: String, scopes: [String!]) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error { return deleteField(b, d, restoreMode) },
	})
}

type deletion int

const (
	deleteMode deletion = iota
	forceDeleteMode
	restoreMode
)

func deleteField(b *fieldBuilder, d *ast.Directive, mode deletion) error {
	if len(b.site.field.Arguments) == 0 {
		return b.errorf("@%s needs an argument that identifies the models", d.Name)
	}
	if mode != deleteMode && b.plan.model.deletedAt == "" {
		return b.errorf("@%s needs a soft deleting model; mark [%s] with @softDeletes or Builder.SoftDeletes", d.Name, b.plan.model.name)
	}
	if err := b.scopesFrom(d); err != nil {
		return err
	}
	b.plan.write = true
	list := b.site.field.Type.Elem != nil
	first := b.site.field.Arguments[0].Name
	return b.setResolver(d.Name, func(c *fieldCall) ([]any, []error) {
		ds, err := c.source()
		if err != nil {
			return c.fail(err)
		}
		if c.parts.empty() {
			var ids []any
			switch v := c.args[first].(type) {
			case nil:
			case []any:
				ids = v
			default:
				ids = []any{v}
			}
			if len(ids) == 0 {
				if list {
					return c.same([]any{}, nil)
				}
				return c.same(nil, nil)
			}
			c.parts.keys, c.parts.hasKeys = ids, true
		}
		model := c.plan.model
		switch mode {
		case forceDeleteMode:
			c.parts.trashed = "with"
		case restoreMode:
			c.parts.trashed = "only"
		}
		q := c.modelQuery(model)
		var rows []Row
		switch {
		case mode == forceDeleteMode || model.deletedAt == "":
			rows, err = ds.Delete(c.ctx, q)
		case mode == restoreMode:
			rows, err = setDeletedAt(c.ctx, ds, q, model, nil)
		default:
			rows, err = setDeletedAt(c.ctx, ds, q, model, now(ds).Format(DateTimeFormat))
		}
		if err != nil {
			return c.fail(err)
		}
		if list {
			return c.same(rowsToAny(rows), nil)
		}
		if len(rows) == 0 {
			return c.same(nil, nil)
		}
		return c.same(rows[0], nil)
	})
}

// setDeletedAt sets the soft delete column of every row the query matches and returns the rows as
// stored.
func setDeletedAt(ctx context.Context, ds DataSource, q Query, model modelRef, value any) ([]Row, error) {
	found, err := ds.Select(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]Row, 0, len(found))
	for _, row := range found {
		updated, err := ds.Update(ctx, model.table, model.key, row[model.key], Row{model.deletedAt: value})
		if err != nil {
			return nil, err
		}
		if updated != nil {
			out = append(out, updated)
		}
	}
	return out, nil
}

// Clock is implemented by a DataSource that decides the current time, such as SQLSource with
// SQLOptions.Now. Soft deletes write it to deleted_at.
type Clock interface {
	Now() time.Time
}

// now returns the DataSource's time, or the current UTC time.
func now(ds DataSource) time.Time {
	if clock, ok := ds.(Clock); ok {
		return clock.Now()
	}
	return time.Now().UTC()
}
