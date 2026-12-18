package sqlite

import (
	"errors"
	"strings"

	"github.com/mattn/go-searchquery"
)

// ErrUnsupportedNot is returned when an exclusion (-term) cannot be expressed
// in FTS5, whose NOT is binary ("a NOT b"): an exclusion needs a positive
// term ANDed with it.
var ErrUnsupportedNot = errors.New("sqlite: -term must be combined with a positive term by AND")

// ToFTS5Query converts a search query to SQLite FTS5 MATCH format
// Example: "hello world" -> "hello AND world"
// Example: "\"hello world\"" -> "\"hello world\""
// Example: "vim emacs OR nano" -> "vim AND (emacs OR nano)"
// Example: "vim -neovim" -> "vim NOT neovim"
func ToFTS5Query(query string, opts ...searchquery.ParserOption) (string, error) {
	if query == "" {
		return "", nil
	}

	parser := searchquery.NewParser(query, opts...)
	ast, err := parser.Parse()
	if err != nil {
		return "", err
	}

	return nodeToFTS5Query(ast)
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

// operand renders node for use as an operand, wrapping compound
// expressions in parentheses.
func operand(node searchquery.Node) (string, error) {
	s, err := nodeToFTS5Query(node)
	if err != nil {
		return "", err
	}
	if _, ok := node.(*searchquery.TermNode); ok {
		return s, nil
	}
	return "(" + s + ")", nil
}

// nodeToFTS5Query recursively converts AST nodes to FTS5 format
func nodeToFTS5Query(node searchquery.Node) (string, error) {
	switch n := node.(type) {
	case *searchquery.TermNode:
		return escapeFTS5Term(n.Phrase), nil
	case *searchquery.AndNode:
		var pos, neg []string
		for _, c := range flatten(n, true) {
			if nn, ok := c.(*searchquery.NotNode); ok {
				s, err := operand(nn.Child)
				if err != nil {
					return "", err
				}
				neg = append(neg, s)
				continue
			}
			s, err := operand(c)
			if err != nil {
				return "", err
			}
			pos = append(pos, s)
		}
		if len(pos) == 0 {
			return "", ErrUnsupportedNot
		}
		s := strings.Join(pos, " AND ")
		if len(neg) == 0 {
			return s, nil
		}
		if len(pos) > 1 {
			s = "(" + s + ")"
		}
		for _, x := range neg {
			s += " NOT " + x
		}
		return s, nil
	case *searchquery.OrNode:
		var parts []string
		for _, c := range flatten(n, false) {
			s, err := operand(c)
			if err != nil {
				return "", err
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, " OR "), nil
	case *searchquery.NotNode:
		return "", ErrUnsupportedNot
	default:
		return "", nil
	}
}

// escapeFTS5Term returns term as an FTS5 bareword when it is one, otherwise
// as a quoted string (phrase).
func escapeFTS5Term(term string) string {
	if isBareword(term) {
		return term
	}
	return `"` + strings.ReplaceAll(term, `"`, `""`) + `"`
}

// isBareword reports whether s can be written unquoted in an FTS5 query:
// only non-ASCII characters, ASCII alphanumerics and "_", and not a keyword.
func isBareword(s string) bool {
	if s == "" {
		return false
	}
	switch s {
	case "AND", "OR", "NOT", "NEAR":
		return false
	}
	for _, r := range s {
		if r >= 0x80 || r == '_' || r == 0x1a ||
			('0' <= r && r <= '9') || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') {
			continue
		}
		return false
	}
	return true
}
