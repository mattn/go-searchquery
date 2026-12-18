package elasticsearch_test

import (
	"testing"

	"github.com/mattn/go-searchquery/dialect/elasticsearch"
)

func TestElasticsearchSyntax(t *testing.T) {
	qs := []struct{ query, want string }{
		{"(a b) OR c", "((a AND b) OR c)"},
		{"vim -neovim", "(vim AND NOT neovim)"},
		{"a -(b OR c)", "(a AND NOT (b OR c))"},
	}
	for _, tt := range qs {
		got, err := elasticsearch.ToQueryString(tt.query)
		if err != nil || got != tt.want {
			t.Errorf("ToQueryString(%q) = %q, %v; want %q", tt.query, got, err, tt.want)
		}
	}
	got, err := elasticsearch.ToMatchQuery("vim -neovim", "content")
	want := `{"bool":{"must":[{"match":{"content":"vim"}},{"bool":{"must_not":[{"match":{"content":"neovim"}}]}}]}}`
	if err != nil || got != want {
		t.Errorf("ToMatchQuery = %s, %v; want %s", got, err, want)
	}
}
