package ddqp

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test_MayHaveMixedKeyword checks the raw-text pre-check that lets a query with
// no mixed-case keyword skip the upper-case twin.
func Test_MayHaveMixedKeyword(t *testing.T) {
	for _, query := range []string{
		"sum:m{a:b Or c:d}", "sum:m{a:b aND c:d}", "sum:m{a NOt in (x)}", "sum:m{a:Or}", "sum:m{iN}", "Not",
	} {
		assert.True(t, mayHaveMixedKeyword(query), query)
	}
	for _, query := range []string{
		"", "sum:m{a:b AND c:d}", "sum:m{a:b and c:d OR e:f or g:h}", "sum:m{a NOT IN (x, y)}",
		"sum:m{a:b} by {host}", "sum:m{orange:Android, Notable:x}", "avg:m{a:b}.rollup(sum, 60)",
		"sum:m{a:b, INDEX:c}", "sum:m{o:r}", "sum:m{a:b} / sum:n{c:d}",
	} {
		assert.False(t, mayHaveMixedKeyword(query), query)
	}
}

// Test_MayHaveMixedKeywordCoversTheTwin checks that the pre-check never says no
// when the upper-case twin has a word to change.
func Test_MayHaveMixedKeywordCoversTheTwin(t *testing.T) {
	for _, query := range []string{
		"sum:m{a:b Or c:d}", "sum:m{a:b And Not c:d}", "sum:m{x In (a, b)}", "sum:m{a:Or}", "sum:m{(a:b oR c:d) AND e}",
		"sum:m{Or, And}", "sum:m{a:b NOt in (x)}",
	} {
		if _, mixed, _ := upperTwin(query, nil); mixed {
			assert.True(t, mayHaveMixedKeyword(query), query)
		}
	}
}

func TestUpperTwinSkipsOnlyCallSpans(t *testing.T) {
	const query = "max(a{exists(Or) And x:y}, b{x:y Or exists(Not) And z:w})"
	ast, err := NewMetricExpressionParser().Parse(query)
	require.NoError(t, err)
	twin, mixed, err := upperTwin(query, callSpans(reflect.ValueOf(ast)))
	require.NoError(t, err)
	assert.True(t, mixed)
	assert.Equal(t, "max(a{exists(Or) AND x:y}, b{x:y OR exists(Not) AND z:w})", twin)
}

// Test_UpperTwinThatCannotBeBuiltIsRefused checks that the twin check fails
// closed: a query with a mixed-case keyword whose upper-case twin cannot be
// built or compared is refused, and not accepted unchecked.
func Test_UpperTwinThatCannotBeBuiltIsRefused(t *testing.T) {
	// the lexer rejects the NUL byte
	_, _, err := upperTwin("sum:m{a Or b} \x00", nil)
	require.ErrorIs(t, err, ErrAmbiguousKeyword)

	const query = "sum:m{a:b Or c:d}"
	_, _, err = upperTwin(query, nil)
	require.NoError(t, err)
	_, err = NewMetricQueryParser().Parse(query)
	require.NoError(t, err)

	// a twin that fails to build, as when a token does not line up with the source
	orig := buildTwin
	buildTwin = func(string, []span) (string, bool, error) { return "", false, ErrAmbiguousKeyword }
	defer func() { buildTwin = orig }()

	_, err = NewMetricQueryParser().Parse(query)
	assert.ErrorIs(t, err, ErrAmbiguousKeyword)
	_, err = NewMetricExpressionParser().Parse(query)
	assert.ErrorIs(t, err, ErrAmbiguousKeyword)
	_, err = NewMetricMonitorParser().Parse("avg(last_5m):" + query + " > 1")
	assert.ErrorIs(t, err, ErrAmbiguousKeyword)

	// a plain query never reaches the twin step
	_, err = NewMetricQueryParser().Parse("sum:m{a:b OR c:d}")
	assert.NoError(t, err)
}

// Test_PlainQuerySkipsTheTwinCheck checks that the pre-check costs no
// allocation, so a query with no mixed-case keyword does no extra lex.
func Test_PlainQuerySkipsTheTwinCheck(t *testing.T) {
	query := "sum:app.requests{env:prod AND host:a OR NOT region:eu} by {host}.rollup(sum, 60)"
	assert.False(t, mayHaveMixedKeyword(query))
	assert.Zero(t, testing.AllocsPerRun(100, func() { mayHaveMixedKeyword(query) }))
}

func benchmarkParse(b *testing.B, query string) {
	parser := NewMetricQueryParser()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := parser.Parse(query); err != nil {
			b.Fatal(err)
		}
	}
}

// Benchmark_ParsePlainQuery parses a query with no mixed-case keyword, which
// skips the upper-case twin. Compare it with Benchmark_ParseMixedCaseQuery,
// which pays for the twin.
func Benchmark_ParsePlainQuery(b *testing.B) {
	benchmarkParse(b, "sum:app.requests{env:prod AND host:a OR NOT region:eu} by {host}")
}

func Benchmark_ParseMixedCaseQuery(b *testing.B) {
	benchmarkParse(b, "sum:app.requests{env:prod And host:a Or Not region:eu} by {host}")
}
