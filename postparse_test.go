package ddqp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test_Filter_CallTermKeepsItsSourceSpelling checks that Text returns the call
// as it was written, and that the negation marker stays outside of it.
func Test_Filter_CallTermKeepsItsSourceSpelling(t *testing.T) {
	for _, call := range []string{
		"exists(tag)", "exists(a.b)", "exists(a:b)", "exists(a/b)", "exists(a-b)", "exists(1)", "exists(1e3)",
		"exists(prefix:Or)", "exists(prefix:OR)", "exists(Or)", "exists(_x)",
	} {
		for _, filter := range []string{call, "!" + call, "-" + call, "env:prod AND NOT " + call, "env:prod AND ! " + call, "env:prod AND !" + call} {
			t.Run(filter, func(t *testing.T) {
				mq, err := NewMetricQueryParser().Parse("sum:m{" + filter + "}")
				require.NoError(t, err)
				params := append([]*Param{mq.Query.Filters.Left}, mq.Query.Filters.Parameters...)
				found := 0
				for _, p := range params {
					if p.Call != nil {
						assert.Equal(t, call, p.Call.Text())
						assert.Equal(t, filter[0] == '!' || filter[0] == '-' || strings.Contains(filter, "AND !"), p.Call.Negative)
						found++
					}
				}
				assert.Equal(t, 1, found)

				me, err := NewMetricExpressionParser().Parse("sum:m{" + filter + "}")
				require.NoError(t, err)
				assert.Contains(t, me.String(), call)
			})
		}
	}

	// a mixed-case operator before a call does not move the source span
	mq, err := NewMetricQueryParser().Parse("sum:m{env:prod And Not exists(tag)}")
	require.NoError(t, err)
	last := mq.Query.Filters.Parameters[len(mq.Query.Filters.Parameters)-1]
	require.NotNil(t, last.Call)
	assert.Equal(t, "exists(tag)", last.Call.Text())
}

func TestFilterCallEdits(t *testing.T) {
	mq, err := NewMetricQueryParser().Parse("sum:m{exists(host)}")
	require.NoError(t, err)
	call := mq.Query.Filters.Left.Call
	call.Arg, call.Negative = "service", true
	assert.Equal(t, "sum:m{!exists(service)}", mq.String())
	assert.Equal(t, "exists(host)", call.Text())
}

// Test_Filter_CallTermOutsideThePlainFormIsRefused checks that a call term is
// refused unless it is exists(tag) with a plain tag key on one line: the
// parser can then give back the call byte for byte, and it never reads two
// calls that differ in their source as one.
func Test_Filter_CallTermOutsideThePlainFormIsRefused(t *testing.T) {
	for _, call := range []string{
		"exists(!tag)", "exists(!!tag)", "exists(+1)", "exists(-1)", "exists(-tag)", "exists(*)", "exists(zone*)",
		"exists(!*)", "exists( tag )", "exists( tag)", "exists(tag )", "exists (tag)", "exists(a b)",
		"exists('x')", "exists(\"x\")", "exists(\"x y\")", "exists(\"x\ny\")", "exists(\"x y\")",
		"exists(\ntag)", "exists(tag\n)", "exists\n(tag)", "exists(a\nb)", "exists()", "exists(a, b)",
		"Exists(tag)", "EXISTS(tag)", "exists(tag", "exists(a=b)", "exists(a,b)", "exists(~a)", "exists(a\\b)",
	} {
		for _, filter := range []string{call, "!" + call, "-" + call, "env:prod AND NOT " + call} {
			t.Run(filter, func(t *testing.T) {
				_, err := NewMetricQueryParser().Parse("sum:m{" + filter + "}")
				assert.Error(t, err)
				_, err = NewMetricExpressionParser().Parse("sum:m{" + filter + "}")
				assert.Error(t, err)
			})
		}
	}

	// a plain form with a refused neighbour is refused as a whole: the grammar
	// has no place for "!" inside the call, and "*" is refused after the parse
	_, err := NewMetricQueryParser().Parse("sum:m{exists(tag) AND NOT exists(!tag)}")
	assert.Error(t, err)
	_, err = NewMetricQueryParser().Parse("sum:m{exists(tag) AND NOT exists(zone*)}")
	assert.ErrorIs(t, err, ErrCallForm)
	_, err = NewMetricQueryParser().Parse("sum:m{exists(\"x\ny\") AND NOT exists(\"x y\")}")
	assert.Error(t, err)
}

// Test_Filter_CallArgumentKeepsItsCase checks that a word spelled like a keyword
// inside a call is a literal that is compared as written: the two calls stay
// two terms, with or without another mixed-case word in the filter.
func Test_Filter_CallArgumentKeepsItsCase(t *testing.T) {
	for _, filter := range []string{
		"exists(prefix:Or) AND NOT exists(prefix:OR)",
		"exists(prefix:OR) AND NOT exists(prefix:Or)",
		"exists(prefix:Or) And Not exists(prefix:OR)",
		"exists(prefix:Or) And Not exists(prefix:or)",
		"env:prod Or exists(a:Not) And Not exists(a:NOT)",
	} {
		t.Run(filter, func(t *testing.T) {
			mq, err := NewMetricQueryParser().Parse("sum:m{" + filter + "}")
			if err != nil {
				assert.ErrorIs(t, err, ErrAmbiguousKeyword)
				return
			}
			var calls []string
			for _, p := range append([]*Param{mq.Query.Filters.Left}, mq.Query.Filters.Parameters...) {
				if p.Call != nil {
					calls = append(calls, p.Call.Text())
				}
			}
			require.Len(t, calls, 2)
			assert.NotEqual(t, calls[0], calls[1])
		})
	}
	// the literal keeps its spelling in the accepted tree
	mq, err := NewMetricQueryParser().Parse("sum:m{exists(prefix:Or) And Not exists(prefix:OR)}")
	require.NoError(t, err)
	assert.Equal(t, "exists(prefix:Or)", mq.Query.Filters.Left.Call.Text())
	assert.Equal(t, "exists(prefix:OR)", mq.Query.Filters.Parameters[len(mq.Query.Filters.Parameters)-1].Call.Text())
}

// Test_Filter_QuotedKeywordIsALiteral checks that a mixed-case word inside a
// quoted value is compared as written, so that two values that differ in case
// stay two values.
func Test_Filter_QuotedKeywordIsALiteral(t *testing.T) {
	mq, err := NewMetricQueryParser().Parse(`sum:m{a:"Or" And Not a:"OR"}`)
	require.NoError(t, err)
	assert.Contains(t, mq.Query.Filters.String(), `"Or"`)
	assert.Contains(t, mq.Query.Filters.String(), `"OR"`)
}

// Test_Expression_GroupClauseMustBeTheLastPositionalArgument checks that a group
// clause that is followed by another positional argument is refused.
func Test_Expression_GroupClauseMustBeTheLastPositionalArgument(t *testing.T) {
	for _, query := range []string{
		"f(sum:m{*}, {host}, sum:n{*})",
		"f(sum:m{*}, {host}, 'a')",
		"f(sum:m{*}, {host}, 3)",
		"f(sum:m{*}, {host}, {env})",
		"f(sum:m{*}, sum:n{*}, {host}, sum:p{*})",
	} {
		t.Run(query, func(t *testing.T) {
			_, err := NewMetricExpressionParser().Parse(query)
			assert.ErrorIs(t, err, ErrGroupClausePosition)
		})
	}
	for _, query := range []string{
		"f(sum:m{*}, sum:n{*}, {host})",
		"f(sum:m{*}, 'a', {host})",
		"f(sum:m{*}, {host}, direction='both')",
		"f(sum:m{*}, {host})",
		"g(f(sum:m{*}, {host}), sum:n{*})",
	} {
		t.Run(query, func(t *testing.T) {
			_, err := NewMetricExpressionParser().Parse(query)
			assert.NoError(t, err)
		})
	}
}

// Test_QuotedLineBreakIsRefused checks that an input where a quoted literal holds
// a line break (LF or CR) is refused by every parser, the check running on the
// raw input before a line break is read as a space. The first filter is the
// reviewer's witness: without the check both values read "Or x" and the filter
// contradicts itself.
func Test_QuotedLineBreakIsRefused(t *testing.T) {
	for _, filter := range []string{
		"a:\"Or\nx\" And Not a:\"Or x\"",
		"a:\"Or\rx\" And Not a:\"Or x\"",
		"a:\"Or\r\nx\" AND NOT a:\"Or x\"",
		"a:'Or\nx' AND NOT a:'Or x'",
		"a:'x\ry'",
		"a:\"x\\\"\ny\"",
		"exists(\"x\ny\") AND NOT exists(\"x y\")",
	} {
		q := "sum:m{" + filter + "}"
		t.Run(q, func(t *testing.T) {
			_, err := NewMetricQueryParser().Parse(q)
			assert.ErrorIs(t, err, ErrQuotedLineBreak)
			_, err = NewMetricExpressionParser().Parse(q)
			assert.ErrorIs(t, err, ErrQuotedLineBreak)
			_, err = NewMetricMonitorParser().Parse("avg(last_5m):" + q + " > 1")
			assert.ErrorIs(t, err, ErrQuotedLineBreak)
			_, err = NewGenericParser().Parse(q)
			assert.ErrorIs(t, err, ErrQuotedLineBreak)
		})
	}

	// a line break outside a literal still reads as a space
	for _, q := range []string{"sum:m{a:b\nAND c:d}", "sum:m{a:\"x y\"\nAND c:'z'}"} {
		_, err := NewMetricQueryParser().Parse(q)
		assert.NoError(t, err, q)
	}
}
