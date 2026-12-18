package mysql

import (
	"errors"
	"strings"

	"github.com/mattn/go-searchquery"
)

// ErrUnsupportedNot is returned for an exclusion (-term) inside OR, which
// boolean mode cannot express: "a -b" means "a but not b".
var ErrUnsupportedNot = errors.New("mysql: -term inside OR is not supported")

// ToBoolean converts a search query to MySQL MATCH AGAINST boolean mode format
// Example: "hello world" -> "+hello +world"
// Example: "\"hello world\"" -> "+\"hello world\""
// Example: "hello OR world" -> "hello world"
// Example: "cat (dog OR bird)" -> "+cat +(dog bird)"
// Example: "cat -dog" -> "+cat -dog"
func ToBoolean(query string, opts ...searchquery.ParserOption) (string, error) {
	if query == "" {
		return "", nil
	}

	parser := searchquery.NewParser(query, opts...)
	ast, err := parser.Parse()
	if err != nil {
		return "", err
	}

	switch ast.(type) {
	case *searchquery.OrNode:
		// Top-level OR: at least one of the optional operands must match.
		return nodeToBoolean(ast)
	default:
		return conjunct(ast)
	}
}

// conjunct renders node as a required (+) or excluded (-) operand.
func conjunct(node searchquery.Node) (string, error) {
	switch n := node.(type) {
	case *searchquery.TermNode:
		return "+" + escapeTerm(n.Phrase), nil
	case *searchquery.NotNode:
		if t, ok := n.Child.(*searchquery.TermNode); ok {
			return "-" + escapeTerm(t.Phrase), nil
		}
		s, err := nodeToBoolean(n.Child)
		if err != nil {
			return "", err
		}
		return "-(" + s + ")", nil
	case *searchquery.AndNode:
		return nodeToBoolean(n)
	default:
		s, err := nodeToBoolean(n)
		if err != nil {
			return "", err
		}
		return "+(" + s + ")", nil
	}
}

// nodeToBoolean recursively converts AST nodes to MySQL boolean mode format
func nodeToBoolean(node searchquery.Node) (string, error) {
	switch n := node.(type) {
	case *searchquery.TermNode:
		return escapeTerm(n.Phrase), nil
	case *searchquery.AndNode:
		left, err := conjunct(n.Left)
		if err != nil {
			return "", err
		}
		right, err := conjunct(n.Right)
		if err != nil {
			return "", err
		}
		return left + " " + right, nil
	case *searchquery.OrNode:
		var parts []string
		for _, c := range []searchquery.Node{n.Left, n.Right} {
			switch c := c.(type) {
			case *searchquery.NotNode:
				return "", ErrUnsupportedNot
			case *searchquery.AndNode:
				s, err := nodeToBoolean(c)
				if err != nil {
					return "", err
				}
				parts = append(parts, "("+s+")")
			default:
				s, err := nodeToBoolean(c)
				if err != nil {
					return "", err
				}
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " "), nil
	case *searchquery.NotNode:
		return conjunct(n)
	default:
		return "", nil
	}
}

// escapeTerm escapes special characters in MySQL boolean mode terms
func escapeTerm(term string) string {
	// Remove quotes if present
	term = strings.Trim(term, "\"")

	// Phrases and terms containing MySQL boolean mode special characters
	// (+ - > < ( ) ~ * " @) are quoted.
	if strings.ContainsAny(term, " +-><()~*\"@") {
		term = strings.ReplaceAll(term, "\"", "\\\"")
		return "\"" + term + "\""
	}
	return term
}
