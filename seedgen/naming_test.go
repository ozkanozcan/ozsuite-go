package seedgen

import "testing"

func TestSeederAndFuncNames(t *testing.T) {
	tests := []struct {
		table, prefix, suffix string
		name, fn              string
	}{
		{"users", "", "", "users_table_seeder", "usersTableSeeder"},
		{"blog_posts", "", "", "blog_posts_table_seeder", "blogPostsTableSeeder"},
		{"my_table", "Customized", "", "customized_my_table_table_seeder", "customizedMyTableTableSeeder"},
		{"my_table", "", "Customizations", "my_table_table_customizations_seeder", "myTableTableCustomizationsSeeder"},
		{"users", "MyPrefix", "v2", "my_prefix_users_table_v2_seeder", "myPrefixUsersTableV2Seeder"},
		{"2fa-codes", "", "", "2fa_codes_table_seeder", "_2faCodesTableSeeder"},
		{"Blog.Posts", "", "", "blog_posts_table_seeder", "blogPostsTableSeeder"},
		{"kullanıcılar", "", "", "kullanıcılar_table_seeder", "kullanıcılarTableSeeder"},
	}
	for _, tt := range tests {
		name, err := SeederName(tt.table, tt.prefix, tt.suffix)
		if err != nil || name != tt.name {
			t.Errorf("SeederName(%q, %q, %q) = %q, %v; want %q", tt.table, tt.prefix, tt.suffix, name, err, tt.name)
		}
		fn, err := FuncName(tt.table, tt.prefix, tt.suffix)
		if err != nil || fn != tt.fn {
			t.Errorf("FuncName(%q, %q, %q) = %q, %v; want %q", tt.table, tt.prefix, tt.suffix, fn, err, tt.fn)
		}
	}
}

func TestNamesNeedALetterOrDigit(t *testing.T) {
	for _, table := range []string{"", "___", "-.-", " "} {
		if _, err := SeederName(table, "", ""); err == nil {
			t.Errorf("SeederName(%q) succeeded", table)
		}
		if _, err := FuncName(table, "", ""); err == nil {
			t.Errorf("FuncName(%q) succeeded", table)
		}
	}
}
