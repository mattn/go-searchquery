package mysql_test

import (
	"errors"
	"testing"

	"github.com/mattn/go-searchquery/dialect/mysql"
)

func TestToBooleanSyntax(t *testing.T) {
	tests := []struct {
		query string
		want  string
	}{
		{"hello OR world", "hello world"},
		{"a OR b OR c", "a b c"},
		{"cat (dog OR bird)", "+cat +(dog bird)"},
		{"(cat OR dog) bird", "+(cat dog) +bird"},
		{"(a b) OR c", "(+a +b) c"},
		{"vim -neovim", "+vim -neovim"},
		{"a -(b OR c)", "+a -(b c)"},
		{`a -"b c"`, `+a -"b c"`},
		{"go-sqlite3", `+"go-sqlite3"`},
	}
	for _, tt := range tests {
		got, err := mysql.ToBoolean(tt.query)
		if err != nil {
			t.Fatalf("ToBoolean(%q) unexpected error: %v", tt.query, err)
		}
		if got != tt.want {
			t.Errorf("ToBoolean(%q) = %q, want %q", tt.query, got, tt.want)
		}
	}
	if _, err := mysql.ToBoolean("a OR -b"); !errors.Is(err, mysql.ErrUnsupportedNot) {
		t.Errorf("ToBoolean(%q) error = %v, want ErrUnsupportedNot", "a OR -b", err)
	}
}
