package postgres_test

import (
	"testing"

	"github.com/mattn/go-searchquery/dialect/postgres"
)

func TestToTsQuerySyntax(t *testing.T) {
	tests := []struct {
		query string
		want  string
	}{
		{"(a b) OR c", "((a & b) | c)"},
		{"vim emacs OR nano", "(vim & (emacs | nano))"},
		{"vim -neovim", "(vim & !neovim)"},
		{"a -(b OR c)", "(a & !(b | c))"},
		{`a -"b c"`, "(a & !(b <-> c))"},
		{"-go-sqlite3", "!'go-sqlite3'"},
	}
	for _, tt := range tests {
		got, err := postgres.ToTsQuery(tt.query)
		if err != nil {
			t.Fatalf("ToTsQuery(%q) unexpected error: %v", tt.query, err)
		}
		if got != tt.want {
			t.Errorf("ToTsQuery(%q) = %q, want %q", tt.query, got, tt.want)
		}
	}
}
