package mongodb

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/mattn/go-searchquery"
)

// ErrUnsupportedNot is returned by ToTextSearch for an exclusion of a group
// (e.g., -(a OR b)); $text negates only words and phrases.
var ErrUnsupportedNot = errors.New("mongodb: $text can exclude only words and phrases")

// ToTextSearch converts a search query to MongoDB $text search format
// Example: "hello world" -> {"$text": {"$search": "hello world"}}
// Note: MongoDB $text with multiple terms uses implicit OR by default
// For AND behavior, use quotes: "\"hello\" \"world\""
func ToTextSearch(query string, opts ...searchquery.ParserOption) (string, error) {
	if query == "" {
		return "{}", nil
	}

	parser := searchquery.NewParser(query, opts...)
	ast, err := parser.Parse()
	if err != nil {
		return "", err
	}

	searchString, err := nodeToTextSearch(ast)
	if err != nil {
		return "", err
	}
	result := map[string]interface{}{
		"$text": map[string]interface{}{
			"$search": searchString,
		},
	}

	jsonBytes, err := json.Marshal(result)
	if err != nil {
		return "", err
	}

	return string(jsonBytes), nil
}

// nodeToTextSearch recursively converts AST nodes to MongoDB text search string
func nodeToTextSearch(node searchquery.Node) (string, error) {
	switch n := node.(type) {
	case *searchquery.TermNode:
		// Check if it's a phrase (contains spaces)
		if strings.Contains(n.Phrase, " ") {
			// Phrase: keep quotes for exact match
			return fmt.Sprintf("\"%s\"", strings.Trim(n.Phrase, "\"")), nil
		}
		// Single term - wrap in quotes for required term (AND behavior)
		return fmt.Sprintf("\"%s\"", n.Phrase), nil
	case *searchquery.AndNode:
		// MongoDB: quoted terms are required (AND)
		left, err := nodeToTextSearch(n.Left)
		if err != nil {
			return "", err
		}
		right, err := nodeToTextSearch(n.Right)
		if err != nil {
			return "", err
		}
		return left + " " + right, nil
	case *searchquery.OrNode:
		// MongoDB: unquoted terms for OR
		left, err := nodeToTextSearch(n.Left)
		if err != nil {
			return "", err
		}
		right, err := nodeToTextSearch(n.Right)
		if err != nil {
			return "", err
		}
		return removeQuotes(left) + " " + removeQuotes(right), nil
	case *searchquery.NotNode:
		// MongoDB: -word excludes a word, -"phrase" a phrase
		t, ok := n.Child.(*searchquery.TermNode)
		if !ok {
			return "", ErrUnsupportedNot
		}
		if strings.Contains(t.Phrase, " ") {
			return fmt.Sprintf("-\"%s\"", strings.Trim(t.Phrase, "\"")), nil
		}
		return "-" + t.Phrase, nil
	default:
		return "", nil
	}
}

// removeQuotes removes surrounding quotes from a string
func removeQuotes(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// ToRegexQuery converts a search query to MongoDB $regex query
// This provides more control but is slower than $text search
// Example: "hello world" -> {"$and": [{"field": {"$regex": "hello", "$options": "i"}}, {"field": {"$regex": "world", "$options": "i"}}]}
func ToRegexQuery(query, field string, opts ...searchquery.ParserOption) (string, error) {
	if query == "" {
		return "{}", nil
	}

	parser := searchquery.NewParser(query, opts...)
	ast, err := parser.Parse()
	if err != nil {
		return "", err
	}

	queryMap := nodeToRegexQuery(ast, field)
	jsonBytes, err := json.Marshal(queryMap)
	if err != nil {
		return "", err
	}

	return string(jsonBytes), nil
}

// nodeToRegexQuery recursively converts AST nodes to MongoDB regex query
func nodeToRegexQuery(node searchquery.Node, field string) interface{} {
	switch n := node.(type) {
	case *searchquery.TermNode:
		// Check if it's a phrase (contains spaces)
		if strings.Contains(n.Phrase, " ") {
			// Phrase: exact match with spaces
			phrase := strings.Trim(n.Phrase, "\"")
			// Escape regex special characters
			phrase = escapeRegex(phrase)
			return map[string]interface{}{
				field: map[string]interface{}{
					"$regex":   phrase,
					"$options": "i", // case insensitive
				},
			}
		}
		// Single term
		term := escapeRegex(n.Phrase)
		return map[string]interface{}{
			field: map[string]interface{}{
				"$regex":   term,
				"$options": "i",
			},
		}
	case *searchquery.AndNode:
		left := nodeToRegexQuery(n.Left, field)
		right := nodeToRegexQuery(n.Right, field)
		return map[string]interface{}{
			"$and": []interface{}{left, right},
		}
	case *searchquery.OrNode:
		left := nodeToRegexQuery(n.Left, field)
		right := nodeToRegexQuery(n.Right, field)
		return map[string]interface{}{
			"$or": []interface{}{left, right},
		}
	case *searchquery.NotNode:
		return map[string]interface{}{
			"$nor": []interface{}{nodeToRegexQuery(n.Child, field)},
		}
	default:
		return map[string]interface{}{}
	}
}

// escapeRegex escapes regex special characters
func escapeRegex(s string) string {
	s = strings.Trim(s, "\"")
	// Escape regex special chars: . * + ? ^ $ { } ( ) | [ ] \
	specialChars := []string{"\\", ".", "*", "+", "?", "^", "$", "{", "}", "(", ")", "|", "[", "]"}
	for _, char := range specialChars {
		s = strings.ReplaceAll(s, char, "\\"+char)
	}
	return s
}
