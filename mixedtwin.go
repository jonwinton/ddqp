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

// upperTwin returns the query with every mixed-case keyword word inside a
// "{...}" written in upper case. mixed says whether there was such a word. Any
// lexer error gives no twin: the parse that follows reports it.
func upperTwin(query string) (twin string, mixed bool) {
	lx, err := lex.Lex("", strings.NewReader(query))
	if err != nil {
		return "", false
	}
	symbols := lex.Symbols()
	punct, closeTok := symbols["Punct"], symbols["Close"]
	var toks []lexer.Token
	for {
		tok, err := lx.Next()
		if err != nil {
			return "", false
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
		case depth > 0 && isMixedKeyword(tok.Value):
			end := tok.Pos.Offset + len(tok.Value)
			if end > len(out) || string(out[tok.Pos.Offset:end]) != tok.Value {
				return "", false
			}
			copy(out[tok.Pos.Offset:end], strings.ToUpper(tok.Value))
			mixed = true
		}
	}
	return string(out), mixed
}

// parseKeywordSafe parses query with parser. When the query has a keyword in
// mixed case inside a filter, it also parses the query with every such word
// written in upper case. The query is accepted only when that upper-case twin
// parses too and has the same tree, apart from the case of the keyword words.
// In every other case, including a twin that does not parse, the query is
// refused with ErrAmbiguousKeyword. The upper-case reading is the one that
// Datadog and the other spellings share, so a mixed-case query is never read in
// a way its upper-case twin is not, and no rule about the words next to it
// decides the matter.
func parseKeywordSafe[T any](parser *participle.Parser[T], query string) (*T, error) {
	got, err := parser.ParseString("", query)
	if err != nil {
		return nil, err
	}
	if twinQuery, mixed := upperTwin(query); mixed {
		twin, err := parser.ParseString("", twinQuery)
		if err != nil || !sameApartFromKeywordCase(reflect.ValueOf(got), reflect.ValueOf(twin)) {
			return nil, ErrAmbiguousKeyword
		}
	}
	if err := finishParse(reflect.ValueOf(got), query); err != nil {
		return nil, err
	}
	return got, nil
}

var lexPositionType = reflect.TypeOf(lexer.Position{})

// sameApartFromKeywordCase compares two ASTs. Positions are ignored, and two
// strings are the same when they are equal, or when they are the same keyword
// word in different cases.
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
		return strings.EqualFold(x, y)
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
