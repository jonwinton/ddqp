package ddqp

import (
	"errors"
	"reflect"
	"regexp"
	"strings"
)

// ErrGroupClausePosition is returned for a function call that has a group
// clause, such as "{host}", before its last positional argument. A group clause
// is the trailing argument of a call, so a query that places it earlier has no
// reading that keeps its place, and the parser refuses it.
var ErrGroupClausePosition = errors.New("ddqp: a group clause must be the last positional argument of a call")

// ErrCallForm is returned for a call term in a filter other than the plain
// form "exists(tag)": the name in lower case, then one tag key of letters,
// digits and "_", ".", ":", "/" and "-" with no "-" in front, with no space,
// quote, "!", "*" or line break anywhere in the call. The parser keeps such a
// call as one opaque term and gives it no meaning, so it accepts only a spelling
// it can hand on byte for byte and refuses every other.
var ErrCallForm = errors.New("ddqp: a call term must be written exists(tag) on one line, with a plain tag key")

// callPattern is the one spelling of a call term the parser accepts.
var callPattern = regexp.MustCompile(`^exists\([A-Za-z0-9_.:/][A-Za-z0-9_.:/-]*\)$`)

// finishParse completes a tree that parsed from query: it refuses a group
// clause that is not the last positional argument of its call and a call term
// that is not in the plain form, and it sets the source text of every call
// term.
func finishParse(v reflect.Value, query string) error {
	return walkAST(v, func(node reflect.Value) error {
		if call, ok := addrOf[ExpressionAggregatorFuction](node); ok {
			for i, arg := range call.More {
				if arg != nil && arg.Group != nil && i != len(call.More)-1 {
					return ErrGroupClausePosition
				}
			}
		}
		if call, ok := addrOf[FilterCall](node); ok {
			raw, ok := callSource(call, query)
			if !ok {
				return ErrCallForm
			}
			call.Raw = raw
		}
		return nil
	})
}

// callSource returns the text of the call, from its name to its closing
// parenthesis, without the "!" or "-" of a negated call. It reports false
// unless that text is in the plain form.
func callSource(call *FilterCall, query string) (string, bool) {
	start, end := call.Pos.Offset, call.EndPos.Offset
	if start < 0 || end > len(query) || start >= end {
		return "", false
	}
	// EndPos is where the next token starts, so the text may end in spaces.
	raw := strings.TrimRight(query[start:end], " \t")
	if call.Negative {
		if raw[0] != '!' && raw[0] != '-' {
			return "", false
		}
		raw = strings.TrimLeft(raw[1:], " \t")
	}
	if !callPattern.MatchString(raw) || call.ArgNegative {
		return "", false
	}
	return raw, true
}

// walkAST calls visit for every struct under v, parents first.
func walkAST(v reflect.Value, visit func(reflect.Value) error) error {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return nil
		}
		return walkAST(v.Elem(), visit)
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			if err := walkAST(v.Index(i), visit); err != nil {
				return err
			}
		}
	case reflect.Struct:
		if err := visit(v); err != nil {
			return err
		}
		for i := 0; i < v.NumField(); i++ {
			if !v.Type().Field(i).IsExported() {
				continue
			}
			if err := walkAST(v.Field(i), visit); err != nil {
				return err
			}
		}
	}
	return nil
}

// addrOf returns the address of v when v is an addressable T.
func addrOf[T any](v reflect.Value) (*T, bool) {
	if !v.CanAddr() {
		return nil, false
	}
	p, ok := v.Addr().Interface().(*T)
	return p, ok
}
