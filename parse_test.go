package searchquery_test

import (
	"strings"
	"testing"

	"github.com/mattn/go-searchquery"
)

func TestParsePrecedence(t *testing.T) {
	tests := []struct {
		query string
		want  string
	}{
		// implicit AND inside parentheses
		{"(a b) OR c", "((a AND b) OR c)"},
		{"c OR (a b)", "(c OR (a AND b))"},
		{"(a b c)", "((a AND b) AND c)"},
		{"((a b) OR (c d)) e", "(((a AND b) OR (c AND d)) AND e)"},
		// OR binds tighter than implicit AND (as on X / Google)
		{"vim emacs OR nano", "(vim AND (emacs OR nano))"},
		{"a OR b c", "((a OR b) AND c)"},
		// explicit AND binds tighter than OR
		{"a AND b OR c", "((a AND b) OR c)"},
		{"a OR b AND c", "(a OR (b AND c))"},
		{"a OR b OR c", "((a OR b) OR c)"},
		// exclusion
		{"vim -neovim", "(vim AND -neovim)"},
		{`foo -"hello world"`, "(foo AND -hello world)"},
		{"a -(b OR c)", "(a AND -(b OR c))"},
		{"-a OR b", "(-a OR b)"},
		{"a --b", "(a AND --b)"},
		// "-" inside a term or alone is literal
		{"go-sqlite3", "go-sqlite3"},
		{"a - b", "((a AND -) AND b)"},
		{"a-", "a-"},
		// full-width (ideographic) space separates terms
		{"猫\u3000犬", "(猫 AND 犬)"},
		{"猫\u3000OR\u3000犬", "(猫 OR 犬)"},
		// keywords need a delimiter
		{"ORANGE ANDROID", "(ORANGE AND ANDROID)"},
		{"(a)OR(b)", "(a OR b)"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			ast, err := searchquery.NewParser(tt.query).Parse()
			if err != nil {
				t.Fatalf("Parse(%q) unexpected error: %v", tt.query, err)
			}
			if got := nodeToString(ast); got != tt.want {
				t.Errorf("Parse(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	for _, q := range []string{
		"", "()", "a OR", "OR a", "a AND", "a ( b", "a ) b", "a -)", "-", "a OR OR b",
	} {
		t.Run(q, func(t *testing.T) {
			if ast, err := searchquery.NewParser(q).Parse(); err == nil {
				// "-" alone is a literal term, everything else must fail
				if q == "-" && nodeToString(ast) == "-" {
					return
				}
				t.Errorf("Parse(%q) = %q, want error", q, nodeToString(ast))
			}
		})
	}
}

func TestParseErrorPosition(t *testing.T) {
	_, err := searchquery.NewParser("猫 AND (犬").Parse()
	if err == nil || !strings.Contains(err.Error(), "position 8") {
		t.Errorf("got %v, want error at position 8", err)
	}
}

func TestLookupRemovesNegatedTerm(t *testing.T) {
	ast, err := searchquery.NewParser("cat -the", searchquery.WithLookup(func(s string) string {
		if s == "the" {
			return ""
		}
		return s
	})).Parse()
	if err != nil {
		t.Fatal(err)
	}
	if got := nodeToString(ast); got != "cat" {
		t.Errorf("got %q, want %q", got, "cat")
	}
}

func TestMatchNotAndPrecedence(t *testing.T) {
	tests := []struct {
		query, content string
		want           bool
	}{
		{"vim -neovim", "I use vim", true},
		{"vim -neovim", "I use vim and neovim", false},
		{`-"hello world" hello`, "hello there", true},
		{`-"hello world" hello`, "hello world", false},
		{"cat -(dog OR bird)", "cat and bird", false},
		{"cat -(dog OR bird)", "cat and fish", true},
		{"(cat dog) OR bird", "a bird", true},
		{"(cat dog) OR bird", "a cat", false},
		{"vim emacs OR nano", "nano only", false},
		{"vim emacs OR nano", "vim and nano", true},
		{"猫　犬", "猫と犬", true},
		{"猫　犬", "猫だけ", false},
	}
	for _, tt := range tests {
		got, err := searchquery.Match(tt.content, tt.query)
		if err != nil {
			t.Fatalf("Match(%q, %q) unexpected error: %v", tt.content, tt.query, err)
		}
		if got != tt.want {
			t.Errorf("Match(%q, %q) = %v, want %v", tt.content, tt.query, got, tt.want)
		}
	}
}
