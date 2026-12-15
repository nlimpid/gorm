package gorm_test

import (
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/utils/tests"
)

func TestTableAliasParsing(t *testing.T) {
	db, err := gorm.Open(tests.DummyDialector{}, &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatalf("failed to open dummy db: %v", err)
	}

	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "simple AS", input: "users AS u", want: "u"},
		{name: "lowercase as", input: "users as u", want: "u"},
		{name: "space alias", input: "users u", want: "u"},
		{name: "multi table", input: "users AS u, orders AS o", want: "u"},
		{name: "placeholder subquery", input: "(?) AS u", want: "u"},
		{name: "inline subquery with column alias", input: "(SELECT id, 'active' AS state, updated_at FROM users) AS u", want: "u"},
		{name: "multiline inline subquery", input: "(SELECT\n  id,\n  'active' AS state,\n  deleted_at\nFROM users) AS u", want: "u"},
		{name: "inline subquery and second table", input: "(SELECT a AS b, c FROM t) AS u, orders AS o", want: "u"},
		{name: "two inline subqueries", input: "(SELECT a AS b, c FROM t1) AS u, (SELECT d AS e, f FROM t2) AS v", want: "u"},
		{name: "nested subqueries", input: "(SELECT (SELECT x AS y FROM t2) AS z, a AS b FROM t1) AS u", want: "u"},
		{name: "quoted literal with parens and AS", input: "(SELECT 'it''s) AS fake,' AS s, id FROM t) AS u", want: "u"},
		{name: "double quoted identifier with paren", input: `(SELECT "col)" AS s, id FROM t) AS u`, want: "u"},
		{name: "backtick table with paren", input: "`a(b)` AS u", want: "u"},
		{name: "inline subquery without outer alias", input: "(SELECT a AS b, c FROM t)", want: ""},
		{name: "index hint", input: "users USE INDEX (idx_a)", want: ""},
		{name: "first table aliased before subquery", input: "users AS u1, (SELECT a AS b, c FROM t) AS u2", want: "u1"},
		{name: "unterminated paren", input: "(SELECT a AS b FROM t", want: ""},
		{name: "unterminated quote before paren", input: "'unterminated (quote", want: ""},
		{name: "unterminated quote inside paren", input: "(SELECT 'unterminated FROM t", want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := db.Table(tc.input)
			if tx.Statement.Table != tc.want {
				t.Errorf("Table(%q): got %q, want %q", tc.input, tx.Statement.Table, tc.want)
			}
		})
	}
}

func TestTableSubqueryWithSoftDelete(t *testing.T) {
	type softUser struct {
		gorm.Model
		Name string
	}

	db, err := gorm.Open(tests.DummyDialector{}, &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatalf("failed to open dummy db: %v", err)
	}

	var users []softUser
	stmt := db.Model(&softUser{}).
		Table("(SELECT id, 'active' AS state, deleted_at FROM users) AS u").
		Find(&users).Statement

	if stmt.Table != "u" {
		t.Fatalf("Statement.Table: got %q, want %q", stmt.Table, "u")
	}
	if !strings.Contains(stmt.SQL.String(), "`u`.`deleted_at` IS NULL") {
		t.Fatalf("unexpected SQL: %s", stmt.SQL.String())
	}
}

func TestTableSubqueryWithSoftDeleteSQLite(t *testing.T) {
	type softUser struct {
		gorm.Model
		Name string
	}

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&softUser{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}

	rows := []softUser{{Name: "alice"}, {Name: "bob"}}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("failed to create users: %v", err)
	}
	if err := db.Delete(&rows[1]).Error; err != nil {
		t.Fatalf("failed to soft delete user: %v", err)
	}

	var got []softUser
	if err := db.Model(&softUser{}).
		Table("(SELECT id, 'active' AS state, name, deleted_at FROM soft_users) AS u").
		Find(&got).Error; err != nil {
		t.Fatalf("query against inline subquery failed: %v", err)
	}
	if len(got) != 1 || got[0].Name != "alice" {
		t.Fatalf("expected only active user alice, got %+v", got)
	}
}
