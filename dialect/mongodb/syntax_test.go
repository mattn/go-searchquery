package mongodb_test

import (
	"errors"
	"testing"

	"github.com/mattn/go-searchquery/dialect/mongodb"
)

func TestMongoDBSyntax(t *testing.T) {
	got, err := mongodb.ToTextSearch(`vim -neovim -"hello world"`)
	want := `{"$text":{"$search":"\"vim\" -neovim -\"hello world\""}}`
	if err != nil || got != want {
		t.Errorf("ToTextSearch = %s, %v; want %s", got, err, want)
	}
	if _, err := mongodb.ToTextSearch("a -(b OR c)"); !errors.Is(err, mongodb.ErrUnsupportedNot) {
		t.Errorf("ToTextSearch error = %v, want ErrUnsupportedNot", err)
	}
	got, err = mongodb.ToRegexQuery("vim -neovim", "content")
	want = `{"$and":[{"content":{"$options":"i","$regex":"vim"}},{"$nor":[{"content":{"$options":"i","$regex":"neovim"}}]}]}`
	if err != nil || got != want {
		t.Errorf("ToRegexQuery = %s, %v; want %s", got, err, want)
	}
}
