package sqlite_test

import (
	"errors"
	"testing"

	"github.com/mattn/go-searchquery/dialect/sqlite"
)

func TestToFTS5QuerySyntax(t *testing.T) {
	tests := []struct {
		query string
		want  string
	}{
		{"vim emacs OR nano", "vim AND (emacs OR nano)"},
		{"(a b) OR c", "(a AND b) OR c"},
		{"(vim OR emacs) go", "(vim OR emacs) AND go"},
		{"a AND b OR c", "(a AND b) OR c"},
		{"a OR b OR c", "a OR b OR c"},
		{"go-sqlite3 OR vim", `"go-sqlite3" OR vim`},
		{`say "hi"`, `say AND hi`},
		{`foo"bar`, `"foo""bar"`},
		{"猫　犬", "猫 AND 犬"},
		{"vim -neovim", "vim NOT neovim"},
		{"a b -c -d", "(a AND b) NOT c NOT d"},
		{"-c a", "a NOT c"},
		{"a -(b OR c)", "a NOT (b OR c)"},
		{`a -"b c"`, `a NOT "b c"`},
		{"(a -b) OR c", "(a NOT b) OR c"},
		{"NEAR", `"NEAR"`},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			got, err := sqlite.ToFTS5Query(tt.query)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("ToFTS5Query(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestToFTS5QueryUnsupportedNot(t *testing.T) {
	for _, q := range []string{"-a", "-a -b", "a OR -b", "-(a b)"} {
		if got, err := sqlite.ToFTS5Query(q); !errors.Is(err, sqlite.ErrUnsupportedNot) {
			t.Errorf("ToFTS5Query(%q) = %q, %v; want ErrUnsupportedNot", q, got, err)
		}
	}
}
