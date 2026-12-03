package migrationgen_test

import (
	"reflect"
	"testing"

	m "github.com/ozkanozcan/ozsuite-go/migrationgen"
)

func TestTypeNamesSplit(t *testing.T) {
	parsed := m.ParseTypeName("decimal(8, 2) unsigned zerofill")
	if parsed.Base != "decimal" || !reflect.DeepEqual(parsed.Args, []string{"8", "2"}) || parsed.Suffix != "unsigned zerofill" {
		t.Errorf("%+v", parsed)
	}

	parsed = m.ParseTypeName("timestamp(3) without time zone")
	if parsed.Base != "timestamp" || parsed.Suffix != "without time zone" {
		t.Errorf("%+v", parsed)
	}

	parsed = m.ParseTypeName("BIGINT UNSIGNED")
	if parsed.Base != "bigint" || parsed.Suffix != "unsigned" || len(parsed.Args) != 0 {
		t.Errorf("%+v", parsed)
	}

	parsed = m.ParseTypeName("enum('a,b','it''s')")
	if !reflect.DeepEqual(parsed.Args, []string{"'a,b'", "'it''s'"}) {
		t.Errorf("%+v", parsed)
	}
	values, ok := m.LiteralList(parsed.Args)
	if !ok || !reflect.DeepEqual(values, []string{"a,b", "it's"}) {
		t.Errorf("values %v %v", values, ok)
	}
	if _, ok := m.LiteralList([]string{"'a'", "b"}); ok {
		t.Error("b is not a literal")
	}
}

func TestSplitTopLevel(t *testing.T) {
	got := m.SplitTopLevel(`a, f(b, c), 'd,e', "g,h", [i,j], k`, ',')
	want := []string{"a", " f(b, c)", " 'd,e'", ` "g,h"`, " [i,j]", " k"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestUnquoteLiteral(t *testing.T) {
	if got, ok := m.UnquoteLiteral("'it''s'"); !ok || got != "it's" {
		t.Errorf("%q %v", got, ok)
	}
	for _, bad := range []string{"it", "'it's'", "'", ""} {
		if _, ok := m.UnquoteLiteral(bad); ok {
			t.Errorf("%q is not a literal", bad)
		}
	}
}

func mapped(driver m.Driver, name string) m.ColumnType {
	typ, _ := m.MapType(driver, name)
	return typ
}

func TestMapsMySQLTypes(t *testing.T) {
	typ, unsigned := m.MapType(m.MySQL, "bigint unsigned")
	if !reflect.DeepEqual(typ, m.Integer(m.SizeBig)) || !unsigned {
		t.Errorf("%+v %v", typ, unsigned)
	}
	if typ, unsigned := m.MapType(m.MySQL, "int"); !reflect.DeepEqual(typ, m.Integer(m.SizeRegular)) || unsigned {
		t.Errorf("%+v %v", typ, unsigned)
	}
	cases := map[string]m.ColumnType{
		"tinyint(1)":                m.Boolean(),
		"bit(1)":                    m.Boolean(),
		"tinyint(4)":                m.Integer(m.SizeTiny),
		"varchar(100)":              m.String(100),
		"char":                      m.Char(1),
		"decimal(10,4)":             m.Decimal(10, 4),
		"decimal":                   m.Decimal(10, 0),
		"datetime(3)":               m.DateTime(3),
		"datetime":                  m.DateTime(0),
		"timestamp":                 m.Timestamp(0),
		"time(2)":                   m.Time(2, false),
		"varbinary(16)":             m.Binary(16, false),
		"binary(16)":                m.Binary(16, true),
		"blob":                      m.Binary(0, false),
		"float":                     m.Float(24),
		"double":                    m.Double(),
		"mediumtext":                m.Text(m.SizeMedium),
		"year":                      m.Year(),
		"json":                      m.JSON(),
		"vector(3)":                 m.Vector(3),
		"point":                     m.Raw("point"),
		"longblob":                  m.Raw("longblob"),
		"bit(8)":                    m.Raw("bit(8)"),
		"enum('draft','published')": m.Enum("draft", "published"),
		"set('a','b')":              m.Set("a", "b"),
		"enum(not quoted)":          m.Raw("enum(not quoted)"),
		"geometry":                  m.Geometry(),
		"smallint(5) unsigned":      m.Integer(m.SizeSmall),
		"mediumint":                 m.Integer(m.SizeMedium),
		"decimal(10,2) unsigned":    m.Decimal(10, 2),
		"uuid":                      m.UUID(),
		"double precision":          m.Double(),
		"tinytext":                  m.Text(m.SizeTiny),
		"longtext":                  m.Text(m.SizeLong),
		"text":                      m.Text(m.SizeRegular),
		"date":                      m.Date(),
		"vector":                    m.Raw("vector"),
		"enum('a','it''s','c, d')":  m.Enum("a", "it's", "c, d"),
		"bool":                      m.Boolean(),
		"varchar":                   m.String(255),
		"float(7,4)":                m.Float(24),
		"numeric(5,2)":              m.Decimal(5, 2),
		"int(11)":                   m.Integer(m.SizeRegular),
		"unknown_type(3)":           m.Raw("unknown_type(3)"),
	}
	for name, want := range cases {
		if got := mapped(m.MySQL, name); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v want %+v", name, got, want)
		}
	}
}

func TestMapsPostgresTypes(t *testing.T) {
	cases := map[string]m.ColumnType{
		"character varying(255)":         m.String(255),
		"character varying":              m.Raw("character varying"),
		"character(2)":                   m.Char(2),
		"timestamp(0) without time zone": m.Timestamp(0),
		"timestamp without time zone":    m.Timestamp(6),
		"timestamp with time zone":       m.Raw("timestamp with time zone"),
		"time(3) with time zone":         m.Time(3, true),
		"time without time zone":         m.Time(6, false),
		"numeric(8,2)":                   m.Decimal(8, 2),
		"numeric":                        m.Raw("numeric"),
		"double precision":               m.Double(),
		"real":                           m.Float(24),
		"integer[]":                      m.Raw("integer[]"),
		"geography(Geometry,4326)":       m.Geography(),
		"geography":                      m.Geography(),
		"geometry(Point,4326)":           m.Raw("geometry(Point,4326)"),
		"geometry":                       m.Geometry(),
		"vector(3)":                      m.Vector(3),
		"inet":                           m.Raw("inet"),
		"smallint":                       m.Integer(m.SizeSmall),
		"integer":                        m.Integer(m.SizeRegular),
		"bigint":                         m.Integer(m.SizeBig),
		"boolean":                        m.Boolean(),
		"text":                           m.Text(m.SizeRegular),
		"jsonb":                          m.JSONB(),
		"json":                           m.JSON(),
		"bytea":                          m.Binary(0, false),
		"uuid":                           m.UUID(),
		"date":                           m.Date(),
	}
	for name, want := range cases {
		if got := mapped(m.Postgres, name); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v want %+v", name, got, want)
		}
	}
}

func TestMapsSQLiteTypes(t *testing.T) {
	cases := map[string]m.ColumnType{
		"varchar":     m.String(255),
		"VARCHAR(40)": m.String(40),
		"tinyint(1)":  m.Boolean(),
		"datetime":    m.Timestamp(m.NoPrecision),
		"numeric":     m.Decimal(8, 2),
		"integer":     m.Integer(m.SizeRegular),
		"float":       m.Float(53),
		"text":        m.Text(m.SizeRegular),
		"blob":        m.Binary(0, false),
		"":            m.Binary(0, false),
		"money":       m.Raw("money"),
		"time":        m.Time(m.NoPrecision, false),
	}
	for name, want := range cases {
		if got := mapped(m.SQLite, name); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %+v want %+v", name, got, want)
		}
	}
}
