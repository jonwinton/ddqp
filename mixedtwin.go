package ddqp

import (
	"errors"
	"reflect"
	"strings"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
)

// ErrAmbiguousKeyword is returned for a filter in which an AND, OR, NOT or IN
// written in a mix of upper and lower case, as in "Or" or "nOt", does not read
// the same as it does in upper case. Such a word is an operator only where an
// operator stands. When the grammar cannot tell that apart from a key, a value
// or a bare tag spelled the same way, for example in "{a:b Or In NOT IN (x)}",
// the parser refuses the query and does not guess.
var ErrAmbiguousKeyword = errors.New("ddqp: a keyword in mixed case is ambiguous here; write it in upper case or lower case")

// isMixedKeyword reports whether word is AND, OR, NOT or IN in a mix of upper
// and lower case: not all upper, not all lower.
func isMixedKeyword(word string) bool {
	op := operatorOf(word)
	return op != "" && word != op && word != strings.ToLower(op)
}

// mayHaveMixedKeyword reports whether query holds a run of letters that is AND,
// OR, NOT or IN in a mix of upper and lower case. It is a cheap superset test on
// the raw text: a mixed-case keyword token is always a whole run of letters,
// because a word that touches another letter is part of a longer word. A query
// without such a run has no mixed-case keyword, so it needs no upper-case twin.
func mayHaveMixedKeyword(query string) bool {
	for i := 0; i < len(query); {
		if !isASCIILetter(query[i]) {
			i++
			continue
		}
		j := i + 1
		for j < len(query) && isASCIILetter(query[j]) {
			j++
		}
		if isMixedKeywordRun(query[i:j]) {
			return true
		}
		i = j
	}
	return false
}

// isMixedKeywordRun is isMixedKeyword for a run of ASCII letters, without
// allocating.
func isMixedKeywordRun(word string) bool {
	if len(word) != 2 && len(word) != 3 {
		return false
	}
	var lower [3]byte
	upper, small := 0, 0
	for k := 0; k < len(word); k++ {
		c := word[k]
		if c >= 'a' {
			small++
		} else {
			upper++
			c |= 0x20
		}
		lower[k] = c
	}
	if upper == 0 || small == 0 {
		return false
	}
	switch string(lower[:len(word)]) {
	case "and", "or", "not", "in":
		return true
	}
	return false
}

func isASCIILetter(c byte) bool {
	return c|0x20 >= 'a' && c|0x20 <= 'z'
}

// span is a range of byte offsets in the query, start included and end not.
type span struct{ start, end int }

// callSpans returns the source range of every call term in the tree. A word
// inside a call is an argument, never a keyword.
func callSpans(v reflect.Value) []span {
	var spans []span
	_ = walkAST(v, func(node reflect.Value) error {
		if call, ok := addrOf[FilterCall](node); ok {
			spans = append(spans, span{call.Pos.Offset, call.EndPos.Offset})
		}
		return nil
	})
	return spans
}

// upperTwin returns the query with every mixed-case keyword word inside a
// "{...}" written in upper case, except a word inside one of skip, which is
// the argument of a call, and a word inside a quoted string, which the lexer
// reads as one token with its quotes. mixed says whether there was such a word.
// When the query cannot be lexed again, or a token does not line up with the
// source text, no twin can be built and the error is ErrAmbiguousKeyword: the
// real parse has already succeeded by now, so the query is refused and not
// accepted unchecked.
func upperTwin(query string, skip []span) (twin string, mixed bool, err error) {
	lx, err := lex.Lex("", strings.NewReader(query))
	if err != nil {
		return "", false, ErrAmbiguousKeyword
	}
	punct, closeTok := lexDef.syms.punct, lexDef.syms.closeTok
	var toks []lexer.Token
	for {
		tok, err := lx.Next()
		if err != nil {
			return "", false, ErrAmbiguousKeyword
		}
		if tok.EOF() {
			break
		}
		toks = append(toks, tok)
	}
	out := []byte(query)
	depth := 0
	for _, tok := range toks {
		switch {
		case tok.Type == punct && tok.Value == "{":
			depth++
		case tok.Type == closeTok && tok.Value == "}" && depth > 0:
			depth--
		case depth > 0 && isMixedKeyword(tok.Value) && !inSpans(tok.Pos.Offset, skip):
			end := tok.Pos.Offset + len(tok.Value)
			if tok.Pos.Offset < 0 || end > len(out) || string(out[tok.Pos.Offset:end]) != tok.Value {
				return "", false, ErrAmbiguousKeyword
			}
			copy(out[tok.Pos.Offset:end], strings.ToUpper(tok.Value))
			mixed = true
		}
	}
	return string(out), mixed, nil
}

// buildTwin is upperTwin; a test replaces it to force a twin that cannot be built.
var buildTwin = upperTwin

func inSpans(offset int, spans []span) bool {
	for _, s := range spans {
		if offset >= s.start && offset < s.end {
			return true
		}
	}
	return false
}

// parseKeywordSafe parses query with parser. A query with no word that could be
// a keyword in mixed case skips the twin step and costs no second lex. When the
// query has a keyword in mixed case inside a filter, it also parses the query
// with every such word written in upper case. The query is accepted only when that upper-case twin
// parses too and has the same tree, apart from the case of the keyword words.
// In every other case, including a twin that cannot be built and a twin that
// does not parse, the query is
// refused with ErrAmbiguousKeyword. The upper-case reading is the one that
// Datadog and the other spellings share, so a mixed-case query is never read in
// a way its upper-case twin is not, and no rule about the words next to it
// decides the matter.
func parseKeywordSafe[T any](parser *participle.Parser[T], query string) (*T, error) {
	got, err := parser.ParseString("", query)
	if err != nil {
		return nil, err
	}
	if err := finishParse(reflect.ValueOf(got), query); err != nil {
		return nil, err
	}
	if !mayHaveMixedKeyword(query) {
		return got, nil
	}
	twinQuery, mixed, err := buildTwin(query, callSpans(reflect.ValueOf(got)))
	if err != nil {
		return nil, err
	}
	if mixed {
		twin, err := parser.ParseString("", twinQuery)
		if err != nil || finishParse(reflect.ValueOf(twin), twinQuery) != nil ||
			!sameApartFromKeywordCase(reflect.ValueOf(got), reflect.ValueOf(twin)) {
			return nil, ErrAmbiguousKeyword
		}
	}
	return got, nil
}

var lexPositionType = reflect.TypeOf(lexer.Position{})

// sameApartFromKeywordCase compares two finished ASTs, after the source text of
// every call term is set. Positions are ignored. Two strings are the same when
// they are equal. The one exception is two strings that are both AND, OR, NOT or
// IN, in any case, which are the same keyword written in different cases: the
// tree holds the word the operator or the keyword-named key was written with.
// A string that is not such a word, for instance a quoted value or the text of a
// call, is compared byte for byte.
func sameApartFromKeywordCase(a, b reflect.Value) bool {
	if a.Kind() != b.Kind() || a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Pointer, reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return sameApartFromKeywordCase(a.Elem(), b.Elem())
	case reflect.Slice, reflect.Array:
		if a.Len() != b.Len() {
			return false
		}
		for i := 0; i < a.Len(); i++ {
			if !sameApartFromKeywordCase(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Struct:
		if a.Type() == lexPositionType {
			return true
		}
		for i := 0; i < a.NumField(); i++ {
			if !sameApartFromKeywordCase(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.String:
		x, y := a.String(), b.String()
		return x == y || operatorOf(x) != "" && operatorOf(x) == operatorOf(y)
	case reflect.Bool:
		return a.Bool() == b.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return a.Int() == b.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return a.Uint() == b.Uint()
	case reflect.Float32, reflect.Float64:
		return a.Float() == b.Float()
	default:
		return false
	}
}
