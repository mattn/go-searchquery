package bleve

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mattn/go-searchquery"
)

// ErrUnsupportedQuery is returned for queries the Bleve query string syntax
// cannot express. It has no grouping: a query is a flat list of required
// (+), excluded (-) and optional terms, so nested AND/OR (e.g., a (b OR c))
// and exclusion of groups are not supported.
var ErrUnsupportedQuery = errors.New("bleve: query string syntax cannot express nested AND/OR groups")

// ToQueryString converts a search query to Bleve query string format
// Bleve uses a query string syntax similar to Lucene
// Example: "hello world" -> "+hello +world"
// Example: "hello OR world" -> "hello world"
// Example: "hello -world" -> "+hello -world"
// Example: "\"hello world\"" -> "\"hello world\""
func ToQueryString(query string, opts ...searchquery.ParserOption) (string, error) {
	if query == "" {
		return "", nil
	}

	parser := searchquery.NewParser(query, opts...)
	ast, err := parser.Parse()
	if err != nil {
		return "", err
	}

	return nodeToQueryString(ast)
}

// flatten collects the operands of a chain of the same binary operator.
func flatten(node searchquery.Node, and bool) []searchquery.Node {
	switch n := node.(type) {
	case *searchquery.AndNode:
		if and {
			return append(flatten(n.Left, and), flatten(n.Right, and)...)
		}
	case *searchquery.OrNode:
		if !and {
			return append(flatten(n.Left, and), flatten(n.Right, and)...)
		}
	}
	return []searchquery.Node{node}
}

// nodeToQueryString converts the AST to a flat Bleve query string
func nodeToQueryString(node searchquery.Node) (string, error) {
	switch n := node.(type) {
	case *searchquery.TermNode:
		return termString(n), nil
	case *searchquery.OrNode:
		// Optional clauses: at least one must match.
		var parts []string
		for _, c := range flatten(n, false) {
			t, ok := c.(*searchquery.TermNode)
			if !ok {
				return "", ErrUnsupportedQuery
			}
			parts = append(parts, termString(t))
		}
		return strings.Join(parts, " "), nil
	default:
		// Required (+) and excluded (-) clauses.
		var parts []string
		for _, c := range flatten(n, true) {
			prefix := "+"
			if nn, ok := c.(*searchquery.NotNode); ok {
				prefix, c = "-", nn.Child
			}
			t, ok := c.(*searchquery.TermNode)
			if !ok {
				return "", ErrUnsupportedQuery
			}
			parts = append(parts, prefix+termString(t))
		}
		return strings.Join(parts, " "), nil
	}
}

// termString renders a term or a quoted phrase
func termString(t *searchquery.TermNode) string {
	if strings.Contains(t.Phrase, " ") {
		return fmt.Sprintf("\"%s\"", strings.Trim(t.Phrase, "\""))
	}
	return escapeTerm(t.Phrase)
}

// escapeTerm escapes special characters in a term
func escapeTerm(term string) string {
	// Remove quotes if present
	term = strings.Trim(term, "\"")

	// Bleve/Lucene special characters: + - = && || > < ! ( ) { } [ ] ^ " ~ * ? : \ /
	specialChars := []string{"+", "-", "=", "&&", "||", ">", "<", "!", "(", ")", "{", "}", "[", "]", "^", "\"", "~", "*", "?", ":", "\\", "/"}
	needsEscape := false
	for _, char := range specialChars {
		if strings.Contains(term, char) {
			needsEscape = true
			break
		}
	}

	if needsEscape {
		// Escape backslashes first
		term = strings.ReplaceAll(term, "\\", "\\\\")
		// Escape quotes
		term = strings.ReplaceAll(term, "\"", "\\\"")
	}
	return term
}
