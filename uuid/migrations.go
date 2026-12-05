package uuid

import "strings"

// ConversionSQL returns SQL for converting a column of text UUIDs to a binary
// column, step by step, for manual execution. It is the counterpart of
// BinaryUuidMigrations::getConversionSql. driver is a Laravel driver name:
// "mysql" or "mariadb", "pgsql", "sqlite" or "sqlsrv". Any other name gets the
// MySQL statements with a note. Table and column names are put into the SQL as
// they are: only pass names you wrote yourself.
func ConversionSQL(table, column, driver string) string {
	var sql string
	switch driver {
	case "mysql", "mariadb":
		sql = mysqlConversion
	case "pgsql":
		sql = postgresConversion
	case "sqlite":
		sql = sqliteConversion
	case "sqlsrv":
		sql = sqlServerConversion
	default:
		sql = mysqlConversion + "\n\n-- Note: This is MySQL syntax. Adjust for your database."
	}

	return strings.NewReplacer("{table}", table, "{column}", column).Replace(sql)
}

// DriverInfo describes how a database stores a binary UUID. It is the
// counterpart of the array of BinaryUuidMigrations::getDatabaseInfo.
type DriverInfo struct {
	// Driver is the driver name that was asked for.
	Driver string
	// ColumnType is the column type of a binary UUID.
	ColumnType string
	// StorageBytes is the size of one value.
	StorageBytes int
	// ConversionFunction turns a text UUID into the binary form.
	ConversionFunction string
	// ReverseFunction turns the binary form back into text.
	ReverseFunction string
	// SupportsNativeUuid is "true", "false" or "unknown".
	SupportsNativeUuid string
	// SupportsEndiannessConversion is true when the database converts byte
	// order itself (SQL Server).
	SupportsEndiannessConversion bool
	// Note is extra advice, or empty.
	Note string
}

// DatabaseInfo returns how driver ("mysql", "mariadb", "pgsql", "sqlite",
// "sqlsrv") stores a binary UUID. Unknown drivers get BINARY(16) and a native
// UUID support of "unknown".
func DatabaseInfo(driver string) DriverInfo {
	switch driver {
	case "mysql", "mariadb":
		return DriverInfo{
			Driver: driver, ColumnType: "BINARY(16)", StorageBytes: 16,
			ConversionFunction: `UNHEX(REPLACE(uuid, "-", ""))`,
			ReverseFunction:    `INSERT(INSERT(INSERT(INSERT(HEX(binary_uuid), 9, 0, "-"), 14, 0, "-"), 19, 0, "-"), 24, 0, "-")`,
			SupportsNativeUuid: "false",
		}
	case "pgsql":
		return DriverInfo{
			Driver: driver, ColumnType: "bytea", StorageBytes: 16,
			ConversionFunction: `decode(replace(uuid, "-", ""), "hex")`,
			ReverseFunction:    `encode(binary_uuid, "hex") with dashes inserted`,
			SupportsNativeUuid: "true",
			Note:               "PostgreSQL has native UUID type, but bytea is used for binary storage",
		}
	case "sqlite":
		return DriverInfo{
			Driver: driver, ColumnType: "BLOB", StorageBytes: 16,
			ConversionFunction: `unhex(replace(uuid, "-", ""))`,
			ReverseFunction:    `hex(binary_uuid) with dashes inserted`,
			SupportsNativeUuid: "false",
		}
	case "sqlsrv":
		return DriverInfo{
			Driver: driver, ColumnType: "uniqueidentifier", StorageBytes: 16,
			ConversionFunction:           `CAST(uuid AS uniqueidentifier)`,
			ReverseFunction:              `CAST(guid AS nvarchar(36))`,
			SupportsNativeUuid:           "true",
			SupportsEndiannessConversion: true,
			Note:                         "SQL Server handles GUID endianness automatically. Use the SqlServerGuid type or the SQL Server helpers for cross-database compatibility.",
		}
	default:
		return DriverInfo{
			Driver: driver, ColumnType: "BINARY(16)", StorageBytes: 16,
			ConversionFunction: "Database-specific function needed",
			ReverseFunction:    "Database-specific function needed",
			SupportsNativeUuid: "unknown",
		}
	}
}

const mysqlConversion = `
-- MySQL/MariaDB: String to Binary UUID Conversion
-- WARNING: Test this process thoroughly before running in production!

-- 1. Add temporary binary column
ALTER TABLE ` + "`{table}`" + ` ADD COLUMN ` + "`{column}_binary`" + ` BINARY(16) NULL AFTER ` + "`{column}`" + `;

-- 2. Populate binary column from string column
UPDATE ` + "`{table}`" + `
SET ` + "`{column}_binary`" + ` = UNHEX(REPLACE(` + "`{column}`" + `, '-', ''))
WHERE ` + "`{column}`" + ` IS NOT NULL;

-- 3. Verify conversion (should return 0)
SELECT COUNT(*) FROM ` + "`{table}`" + `
WHERE ` + "`{column}`" + ` IS NOT NULL
AND ` + "`{column}_binary`" + ` IS NULL;

-- 4. After updating your application code:
-- ALTER TABLE ` + "`{table}`" + ` DROP COLUMN ` + "`{column}`" + `;
-- ALTER TABLE ` + "`{table}`" + ` CHANGE ` + "`{column}_binary`" + ` ` + "`{column}`" + ` BINARY(16) NOT NULL;
`

const postgresConversion = `
-- PostgreSQL: String to Binary UUID Conversion
-- WARNING: Test this process thoroughly before running in production!

-- 1. Add temporary bytea column
ALTER TABLE "{table}" ADD COLUMN "{column}_binary" bytea;

-- 2. Populate binary column from string column
UPDATE "{table}"
SET "{column}_binary" = decode(replace("{column}", '-', ''), 'hex')
WHERE "{column}" IS NOT NULL;

-- 3. Verify conversion (should return 0)
SELECT COUNT(*) FROM "{table}"
WHERE "{column}" IS NOT NULL
AND "{column}_binary" IS NULL;

-- 4. After updating your application code:
-- ALTER TABLE "{table}" DROP COLUMN "{column}";
-- ALTER TABLE "{table}" RENAME COLUMN "{column}_binary" TO "{column}";
`

const sqliteConversion = `
-- SQLite: String to Binary UUID Conversion
-- WARNING: Test this process thoroughly before running in production!

-- 1. Add temporary blob column
ALTER TABLE ` + "`{table}`" + ` ADD COLUMN ` + "`{column}_binary`" + ` BLOB;

-- 2. Populate binary column from string column
UPDATE ` + "`{table}`" + `
SET ` + "`{column}_binary`" + ` = unhex(replace(` + "`{column}`" + `, '-', ''))
WHERE ` + "`{column}`" + ` IS NOT NULL;

-- 3. Verify conversion (should return 0)
SELECT COUNT(*) FROM ` + "`{table}`" + `
WHERE ` + "`{column}`" + ` IS NOT NULL
AND ` + "`{column}_binary`" + ` IS NULL;

-- 4. After updating your application code, recreate table:
-- (SQLite doesn't support dropping columns easily)
-- CREATE TABLE {table}_new AS SELECT {column}_binary AS {column}, ... FROM {table};
-- DROP TABLE {table};
-- ALTER TABLE {table}_new RENAME TO {table};
`

const sqlServerConversion = `
-- SQL Server: String to uniqueidentifier GUID Conversion
-- WARNING: Test this process thoroughly before running in production!
-- Note: SQL Server's uniqueidentifier handles endianness automatically

-- 1. Add temporary uniqueidentifier column
ALTER TABLE [{table}] ADD [{column}_guid] uniqueidentifier NULL;

-- 2. Populate GUID column from string column using automatic conversion
UPDATE [{table}]
SET [{column}_guid] = CAST([{column}] AS uniqueidentifier)
WHERE [{column}] IS NOT NULL;

-- 3. Verify conversion (should return 0)
SELECT COUNT(*) FROM [{table}]
WHERE [{column}] IS NOT NULL
AND [{column}_guid] IS NULL;

-- 4. After updating your application code to use the SQL Server GUID helpers:
-- ALTER TABLE [{table}] DROP COLUMN [{column}];
-- EXEC sp_rename '{table}.{column}_guid', '{column}', 'COLUMN';

-- Note: SQL Server handles GUID endianness automatically in uniqueidentifier columns.
-- Use UuidFromSqlServer and UuidToSqlServer for proper byte order handling when
-- working with other databases.
`
