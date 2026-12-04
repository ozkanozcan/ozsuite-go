package lighthouse

import "testing"

func TestNaming(t *testing.T) {
	cases := map[string][2]string{
		"studly blog_post": {Studly("blog_post"), "BlogPost"},
		"studly orderBy":   {Studly("orderBy"), "OrderBy"},
		"snake BlogPost":   {Snake("BlogPost"), "blog_post"},
		"snake userID":     {Snake("userID"), "user_id"},
		"snake HTMLPage":   {Snake("HTMLPage"), "html_page"},
		"table User":       {TableFor("User"), "users"},
		"table BlogPost":   {TableFor("BlogPost"), "blog_posts"},
		"table Category":   {TableFor("Category"), "categories"},
		"table Address":    {TableFor("Address"), "addresses"},
		"table Person":     {TableFor("Person"), "people"},
		"singular":         {Singular("categories"), "category"},
		"singular users":   {Singular("users"), "user"},
		"singular address": {Singular("addresses"), "address"},
		"enum value":       {enumValueName("created_at"), "CREATED_AT"},
		"basename":         {classBasename(`App\Models\User`), "User"},
	}
	for name, c := range cases {
		if c[0] != c[1] {
			t.Errorf("%s: got %q, want %q", name, c[0], c[1])
		}
	}
}

func TestSQLDialects(t *testing.T) {
	q := Query{
		Table: "posts",
		Conditions: []Condition{
			Eq("user_id", 1), In{Column: "id", Values: []any{1, 2}}, Compare{Column: "title", Operator: OpLike, Value: "%a%"},
			Compare{Column: "created_at", Operator: OpEq, Value: 2026, Part: PartYear}, Eq("body", nil),
			Any{Eq("a", 1), Not{Condition: Null{Column: "b"}}}, Between{Column: "votes", Low: 1, High: 5, Negate: true},
		},
		Orders: []Order{{Column: "id", Descending: true}},
		Limit:  10, Offset: 20,
	}
	want := map[Dialect]string{
		SQLite:   `select * from "posts" where "user_id" = ? and "id" in (?, ?) and "title" like ? and cast(strftime('%Y', "created_at") as integer) = ? and "body" is null and ("a" = ? or not ("b" is null)) and "votes" not between ? and ? order by "id" desc limit 10 offset 20`,
		Postgres: `select * from "posts" where "user_id" = $1 and "id" in ($2, $3) and "title" ilike $4 and extract(year from "created_at") = $5 and "body" is null and ("a" = $6 or not ("b" is null)) and "votes" not between $7 and $8 order by "id" desc limit 10 offset 20`,
		MySQL:    "select * from `posts` where `user_id` = ? and `id` in (?, ?) and `title` like ? and YEAR(`created_at`) = ? and `body` is null and (`a` = ? or not (`b` is null)) and `votes` not between ? and ? order by `id` desc limit 10 offset 20",
	}
	for d, expected := range want {
		got, args, err := buildSelect(d, q)
		if err != nil || got != expected || len(args) != 8 {
			t.Errorf("%s:\n got  %s (%d args, %v)\n want %s", d, got, len(args), err, expected)
		}
	}
	insert, _ := buildInsert(Postgres, "users", Row{"name": "a", "email": "b"}, "id")
	if insert != `insert into "users" ("email", "name") values ($1, $2) returning "id"` {
		t.Errorf("insert: %s", insert)
	}
	agg, _, _ := buildAggregate(MySQL, Query{Table: "posts"}, Aggregate{Function: AggCountDistinct, Column: "user_id", GroupBy: "status"})
	if agg != "select `status` as lighthouse_group, count(distinct `user_id`) as lighthouse_aggregate from `posts` group by `status`" {
		t.Errorf("aggregate: %s", agg)
	}
}
