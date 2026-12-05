package uuid

import "go.laravel.com/db"

// BinaryColumn adds a 16 byte binary column for a [BinaryUuid]: BINARY(16) on
// MySQL and MariaDB, BLOB on SQLite and bytea on PostgreSQL. It is the
// counterpart of BinaryUuidMigrations::addBinaryUuidColumn. Chain Nullable,
// Index and the other column methods on the result.
//
//	schema.Create(ctx, "documents", func(t *db.Blueprint) {
//		uuid.BinaryPrimary(t, "id")
//		uuid.BinaryColumn(t, "folder_id").Nullable().Index()
//	})
func BinaryColumn(t *db.Blueprint, name string) *db.Column {
	return t.Binary(name).Length(16).Fixed()
}

// BinaryPrimary adds a 16 byte binary primary key column, like
// BinaryUuidMigrations::addBinaryUuidPrimary. An empty name means "id".
func BinaryPrimary(t *db.Blueprint, name string) *db.Column {
	if name == "" {
		name = "id"
	}

	return BinaryColumn(t, name).Primary()
}

// BinaryForeign adds a 16 byte binary column that references column of table
// (BinaryUuidMigrations::addBinaryUuidForeign). Chain CascadeOnDelete and the
// other foreign key methods on the result. The referenced column must be a
// binary column of the same size.
func BinaryForeign(t *db.Blueprint, name, table, column string) *db.ForeignKey {
	BinaryColumn(t, name)

	return t.Foreign(name).References(table, column)
}
