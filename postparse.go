package ddqp

import (
	"errors"
	"reflect"
	"strings"
)

// ErrGroupClausePosition is returned for a function call that has a group
// clause, such as "{host}", before its last positional argument. A group clause
// is the trailing argument of a call, so a query that places it earlier has no
// reading that keeps its place, and the parser refuses it.
var ErrGroupClausePosition = errors.New("ddqp: a group clause must be the last positional argument of a call")

// finishParse completes a tree that parsed from query: it refuses a group
// clause that is not the last positional argument of its call, and it sets the
// source text of every call term.
func finishParse(v reflect.Value, query string) error {
	if err := walkAST(v, func(node reflect.Value) error {
		if call, ok := addrOf[ExpressionAggregatorFuction](node); ok {
			for i, arg := range call.More {
				if arg != nil && arg.Group != nil && i != len(call.More)-1 {
					return ErrGroupClausePosition
				}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return walkAST(v, func(node reflect.Value) error {
		if call, ok := addrOf[FilterCall](node); ok {
			call.Raw = callSource(call, query)
		}
		return nil
	})
}

// callSource returns the text of the call, from its name to its closing
// parenthesis. Without usable positions it returns "", and Text rebuilds the
// call from its parts.
func callSource(call *FilterCall, query string) string {
	start, end := call.Pos.Offset, call.EndPos.Offset
	if start < 0 || end > len(query) || start >= end {
		return ""
	}
	raw := query[start:end]
	if call.Negative {
		raw = strings.TrimLeft(strings.TrimPrefix(raw, "!"), " \t")
	}
	return strings.TrimSpace(raw)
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
