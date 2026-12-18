package meilisearch_test

import (
	"errors"
	"testing"

	"github.com/mattn/go-searchquery/dialect/meilisearch"
)

func TestMeilisearchSyntax(t *testing.T) {
	qs := []struct{ query, want string }{
		{"vim -neovim", "vim -neovim"},
		{`vim -"hello world"`, `vim -"hello world"`},
	}
	for _, tt := range qs {
		got, err := meilisearch.ToQuery(tt.query)
		if err != nil || got != tt.want {
			t.Errorf("ToQuery(%q) = %q, %v; want %q", tt.query, got, err, tt.want)
		}
	}
	if _, err := meilisearch.ToQuery("a -(b OR c)"); !errors.Is(err, meilisearch.ErrUnsupportedNot) {
		t.Errorf("ToQuery error = %v, want ErrUnsupportedNot", err)
	}
	fs := []struct{ query, want string }{
		{"vim -neovim", `(title = "vim" AND NOT title = "neovim")`},
		{"(a b) OR c", `((title = "a" AND title = "b") OR title = "c")`},
	}
	for _, tt := range fs {
		got, err := meilisearch.ToFilter("title", tt.query)
		if err != nil || got != tt.want {
			t.Errorf("ToFilter(%q) = %q, %v; want %q", tt.query, got, err, tt.want)
		}
	}
}
