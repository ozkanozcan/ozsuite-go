package seedgen

import (
	"strings"
	"unicode"
)

// snake turns CamelCase, kebab-case and snake_case text into lowercase words
// joined by "_". Letters and digits are kept (also non-ASCII ones, which Go
// allows in identifiers); everything else separates words.
func snake(text string) string {
	var out strings.Builder
	previousLower := false
	pendingSeparator := false
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			pendingSeparator = out.Len() > 0
			previousLower = false
			continue
		}
		if pendingSeparator || (unicode.IsUpper(r) && previousLower) {
			out.WriteByte('_')
			pendingSeparator = false
		}
		out.WriteRune(unicode.ToLower(r))
		previousLower = unicode.IsLower(r) || unicode.IsDigit(r)
	}
	return out.String()
}

// words returns the snake_case words of a seeder name for table, in iSeed's
// order: prefix, table, "table", suffix, "seeder".
func words(table, prefix, suffix string) ([]string, error) {
	tablePart := snake(table)
	if tablePart == "" {
		return nil, invalidName(table, "a table name needs at least one letter or digit")
	}
	var parts []string
	if p := snake(prefix); p != "" {
		parts = append(parts, p)
	}
	parts = append(parts, tablePart, "table")
	if s := snake(suffix); s != "" {
		parts = append(parts, s)
	}
	return append(parts, "seeder"), nil
}

// SeederName returns the name of the seeder for a table, the Go spelling of
// iSeed's {Prefix}{Table}Table{Suffix}Seeder class: "users" becomes
// "users_table_seeder"; with the prefix "Customized" and the suffix "Backup" it
// becomes "customized_users_table_backup_seeder". It is the name db:seed takes
// and the file name without ".go".
func SeederName(table, prefix, suffix string) (string, error) {
	parts, err := words(table, prefix, suffix)
	if err != nil {
		return "", err
	}
	return strings.Join(parts, "_"), nil
}

// FuncName returns the Go function of the seeder for a table, such as
// "usersTableSeeder". A name that would start with a digit gets a leading
// underscore.
func FuncName(table, prefix, suffix string) (string, error) {
	parts, err := words(table, prefix, suffix)
	if err != nil {
		return "", err
	}
	// Words may hold several "_"-joined pieces (the table part of a name
	// like "blog_posts"), so split again.
	var pieces []string
	for _, part := range parts {
		pieces = append(pieces, strings.Split(part, "_")...)
	}
	var out strings.Builder
	for i, piece := range pieces {
		if i == 0 {
			out.WriteString(piece)
			continue
		}
		runes := []rune(piece)
		out.WriteRune(unicode.ToUpper(runes[0]))
		out.WriteString(string(runes[1:]))
	}
	name := out.String()
	if r := []rune(name)[0]; unicode.IsDigit(r) {
		name = "_" + name
	}
	return name, nil
}
