package nestedset

import (
	"strings"

	"go.laravel.com/db"
)

// Columns adds the nested set columns (_lft, _rgt, parent_id) and an index on
// them to a table, like the nestedSet() blueprint macro of kalnoy/nestedset:
//
//	schema.Create(ctx, "categories", func(t *db.Blueprint) {
//		t.ID()
//		t.String("name")
//		nestedset.Columns(t)
//	})
func Columns(t *db.Blueprint) {
	t.Integer(LFT).Unsigned().Default(0)
	t.Integer(RGT).Unsigned().Default(0)
	t.Integer(ParentIDColumn).Unsigned().Nullable()
	t.Index(LFT, RGT, ParentIDColumn)
}

// DropColumns drops the columns and the index that [Columns] added. table is
// the name of the table, which names the index.
func DropColumns(t *db.Blueprint, table string) {
	name := strings.ToLower(table + "_" + strings.Join([]string{LFT, RGT, ParentIDColumn}, "_") + "_index")
	t.DropIndex(strings.NewReplacer("-", "_", ".", "_").Replace(name))
	t.DropColumn(LFT, RGT, ParentIDColumn)
}
