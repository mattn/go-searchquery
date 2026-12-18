package bleve

import (
	"errors"
	"testing"
)

func TestBleveSyntax(t *testing.T) {
	tests := []struct{ query, want string }{
		{"vim -neovim", "+vim -neovim"},
		{`vim -"hello world"`, `+vim -"hello world"`},
		{"-neovim", "-neovim"},
		{"a OR b OR c", "a b c"},
		{"猫　犬", "+猫 +犬"},
	}
	for _, tt := range tests {
		got, err := ToQueryString(tt.query)
		if err != nil || got != tt.want {
			t.Errorf("ToQueryString(%q) = %q, %v; want %q", tt.query, got, err, tt.want)
		}
	}
	// The query string syntax has no grouping, so these cannot be expressed.
	for _, q := range []string{"cat AND (dog OR mouse)", "(a b) OR c", "a -(b OR c)", "a OR -b"} {
		if got, err := ToQueryString(q); !errors.Is(err, ErrUnsupportedQuery) {
			t.Errorf("ToQueryString(%q) = %q, %v; want ErrUnsupportedQuery", q, got, err)
		}
	}
}
