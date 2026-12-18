// Package spec turns what a developer types (names and field lists) into the
// names and Go snippets the templates use, so templates stay free of logic.
package spec

import (
	"fmt"
	"strings"
	"unicode"
)

// Names is one concept in every spelling the generated code needs.
type Names struct {
	Raw    string // as typed
	Pascal string // PaymentAttempt: exported Go identifiers
	Camel  string // paymentAttemptID: unexported Go identifiers
	JS     string // paymentAttemptId: JSON (camel) and messages
	Snake  string // payment_attempt: columns, tables, JSON (snake), error codes
	Kebab  string // payment-attempt: routes, permissions, event names
	Lower  string // paymentattempt: Go package names
}

// NewNames splits s on case changes, digits boundaries, spaces, '-' and '_'.
func NewNames(s string) (Names, error) {
	words := splitWords(s)
	if len(words) == 0 {
		return Names{}, fmt.Errorf("%q is not a name", s)
	}
	for _, w := range words {
		for _, r := range w {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				return Names{}, fmt.Errorf("%q has %q: use letters and digits", s, r)
			}
			if r > unicode.MaxASCII {
				return Names{}, fmt.Errorf("%q has %q: use ASCII letters and digits", s, r)
			}
		}
	}
	if unicode.IsDigit(rune(words[0][0])) {
		return Names{}, fmt.Errorf("%q starts with a digit", s)
	}
	n := Names{Raw: s}
	for i, w := range words {
		lw := strings.ToLower(w)
		title := strings.ToUpper(lw[:1]) + lw[1:]
		if initialisms[lw] {
			title = strings.ToUpper(lw)
		} else if one, ok := strings.CutSuffix(lw, "s"); ok && initialisms[one] {
			title = strings.ToUpper(one) + "s" // IDs, URLs
		}
		n.Pascal += title
		if i == 0 {
			n.Camel += lw
			n.JS += lw
		} else {
			n.Camel += title
			n.JS += strings.ToUpper(lw[:1]) + lw[1:]
		}
		n.Lower += lw
	}
	lower := make([]string, len(words))
	for i, w := range words {
		lower[i] = strings.ToLower(w)
	}
	n.Snake = strings.Join(lower, "_")
	n.Kebab = strings.Join(lower, "-")
	return n, nil
}

// Words is the name as words in a sentence: "payment attempt".
func (n Names) Words() string { return strings.ReplaceAll(n.Snake, "_", " ") }

// Sentence is Words with a capital first letter: "Payment attempt".
func (n Names) Sentence() string {
	w := n.Words()
	return strings.ToUpper(w[:1]) + w[1:]
}

// Plural is the English plural of the last word, for tables, routes and lists.
func (n Names) Plural() Names {
	words := splitWords(n.Raw)
	last := strings.ToLower(words[len(words)-1])
	words[len(words)-1] = pluralWord(last)
	p, _ := NewNames(strings.Join(words, "_"))
	return p
}

// initialisms keep Go's spelling (ID, URL, API) in exported and unexported names.
var initialisms = map[string]bool{"id": true, "url": true, "api": true, "http": true, "uuid": true, "json": true, "sql": true, "ip": true, "uri": true, "https": true}

func splitWords(s string) []string {
	var words []string
	var cur []rune
	runes := []rune(strings.TrimSpace(s))
	flush := func() {
		if len(cur) > 0 {
			words = append(words, string(cur))
			cur = nil
		}
	}
	for i, r := range runes {
		switch {
		case r == '-' || r == '_' || r == ' ' || r == '.':
			flush()
			continue
		case unicode.IsUpper(r) && len(cur) > 0:
			prev := runes[i-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			// An initialism's plural keeps its s: ConnectionIDs is connection_ids.
			plural := nextLower && runes[i+1] == 's' && (i+2 == len(runes) || !unicode.IsLower(runes[i+2]))
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower && !plural) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return words
}

func pluralWord(w string) string {
	if irregular, ok := irregularPlurals[w]; ok {
		return irregular
	}
	switch {
	case strings.HasSuffix(w, "y") && len(w) > 1 && !strings.ContainsRune("aeiou", rune(w[len(w)-2])):
		return w[:len(w)-1] + "ies"
	case strings.HasSuffix(w, "s"), strings.HasSuffix(w, "x"), strings.HasSuffix(w, "z"),
		strings.HasSuffix(w, "ch"), strings.HasSuffix(w, "sh"):
		return w + "es"
	}
	return w + "s"
}

var irregularPlurals = map[string]string{
	"person": "people", "child": "children", "status": "statuses", "data": "data", "money": "money",
}

// goKeywords cannot name a field: the generated unexported field would not compile.
var goKeywords = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true, "default": true,
	"defer": true, "else": true, "fallthrough": true, "for": true, "func": true, "go": true, "goto": true,
	"if": true, "import": true, "interface": true, "map": true, "package": true, "range": true,
	"return": true, "select": true, "struct": true, "switch": true, "type": true, "var": true,
}
