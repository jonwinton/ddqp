package ddqp

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// filterAST parses the filter with the query parser and returns its AST with
// the positions cleared.
func filterAST(t *testing.T, filter string) (*MetricFilter, error) {
	t.Helper()
	mq, err := NewMetricQueryParser().Parse("sum:app.requests{" + filter + "}")
	if err != nil {
		return nil, err
	}
	return withoutPositions(filterOf(mq)), nil
}

// refusedMixedCase reports whether err is the refusal of a mixed-case keyword.
// It requires the reason for the refusal: the filter has a mixed-case word, and
// either its upper-case spelling is no query or it reads as another tree.
func refusedMixedCase(t *testing.T, filter string, err error) bool {
	t.Helper()
	if !errors.Is(err, ErrAmbiguousKeyword) {
		return false
	}
	query := "sum:app.requests{" + filter + "}"
	twinQuery, mixed := upperTwin(query)
	require.True(t, mixed, filter)
	parser := NewMetricQueryParser().parser
	got, gotErr := parser.ParseString("", query)
	require.NoError(t, gotErr, filter)
	twin, twinErr := parser.ParseString("", twinQuery)
	if twinErr == nil {
		require.False(t, sameApartFromKeywordCase(reflect.ValueOf(got), reflect.ValueOf(twin)), "refused with the same tree as the upper-case twin: %s", filter)
	}
	return true
}

// pairedTemplates put %o where an operator stands and %w where a key, a value,
// a bare tag or a list item stands, in every place the two can meet. Read with
// the operator in upper case and a plain word for %w, the filter has the AST
// that the same filter has with any operator spelling and any keyword-named
// word, apart from that word.
var pairedTemplates = map[string][]string{
	"and/or": {
		"env:prod %o %w:x",
		"env:prod %o !%w:x",
		"%w:x %o env:prod",
		"%w:x %o %w:y",
		"env:prod %o %w:x %o %w:y",
		"env:prod %o k:%w",
		"k:%w %o env:prod",
		"k:%w %o %w:x",
		"env:prod %o k:(a %o %w)",
		"env:prod %o k:(%w, a)",
		"env:prod %o %w IN (x)",
		"env:prod %o %w NOT IN (x)",
		"env:prod %o %w in (x)",
		"%w IN (x) %o env:prod",
		"env:prod %o k IN (%w, a)",
		"env:prod %o k NOT IN (a, %w)",
		"k IN (%w, a) %o env:prod",
		"env:prod %o (%w:x %o y:z)",
		"(%w:x) %o (y:z)",
		"env:prod %o %w",
		"%w %o env:prod",
		"$v %o %w:x",
		"env:prod %o *",
		"* %o %w:x",
		"env:prod %o %w:>x",
		"env:prod %o %w:~x*",
		"env:prod %o NOT %w:x",
		"env:prod %o !%w IN (x)",
	},
	"not": {
		"%o %w:x",
		"%o !%w:x",
		"env:prod AND %o %w:x",
		"env:prod %o %w:x",
		"env:prod, %o %w:x",
		"env:prod %o %w IN (x)",
		"env:prod AND %o %w IN (x)",
		"env:prod %o k:%w",
		"%o k:%w",
		"k:(%o %w)",
		"%o (%w:x AND y:z)",
		"env:prod %o (%w:x)",
		"k %o %w",
		"k %o %w, env:prod",
	},
	"in": {
		"k %o (%w, a)",
		"k %o (a, %w)",
		"%w %o (%w)",
		"env:prod AND %w %o (x)",
		"env:prod OR %w %o (%w)",
		"k NOT %o (%w)",
		"%w:x, k %o (a, %w)",
	},
}

var pairedOperators = map[string][]string{
	"and/or": {"And", "aND", "Or", "oR"},
	"not":    {"Not", "nOT"},
	"in":     {"In", "iN"},
}

// Every filter below is read like its upper-case twin or refused.
func Test_Filter_KeywordOperatorsPairedWithKeywordWords(t *testing.T) {
	accepted, refused := 0, 0
	defer func() {
		assert.Positive(t, accepted)
		assert.Positive(t, refused)
	}()
	for group, templates := range pairedTemplates {
		for _, op := range pairedOperators[group] {
			for _, word := range keywordSpellings {
				for _, tmpl := range templates {
					filter := strings.ReplaceAll(strings.ReplaceAll(tmpl, "%o", op), "%w", word)
					t.Run(filter, func(t *testing.T) {
						got, err := filterAST(t, filter)
						if refusedMixedCase(t, filter, err) {
							refused++
							return
						}
						require.NoError(t, err)
						accepted++
						twinQuery, _ := upperTwin("sum:app.requests{" + filter + "}")
						twin, err := filterAST(t, strings.TrimSuffix(strings.TrimPrefix(twinQuery, "sum:app.requests{"), "}"))
						require.NoError(t, err, "taken with an upper-case twin that does not parse")
						assert.True(t, sameApartFromKeywordCase(reflect.ValueOf(twin), reflect.ValueOf(got)), filter)
					})
				}
			}
		}
	}
}

// Test_Filter_AmbiguousKeywordIsRefused checks the filters that an earlier
// version read in a way their upper-case spelling is not read, and the
// filters whose upper-case spelling is no filter. Every parser refuses each
// one, and none is guessed: most with ErrAmbiguousKeyword, and a few as a
// syntax error.
func Test_Filter_AmbiguousKeywordIsRefused(t *testing.T) {
	for _, filter := range []string{
		// "Or" as a key against "OR" as the operator, and the other way round
		"a:b Or In NOT IN (x)",
		"a:b Or In Not In (x)",
		"a:b OR In NOT IN (x)",
		"env:prod Or In (x)",
		"env:prod Or Not In (x)",
		"env:prod And Not IN (x)",
		"env:prod And In IN (x)",
		"env:prod And NOT And k:v",
		// a keyword as the key after an operator
		"env:prod Or In:x",
		"env:prod aND iN:x",
		"env:prod Or In:x And Not:y",
		"env:prod Not In:x",
		"env:prod And Or:x",
		"a:b AND And:c",
		"k: And c:d",
		// a NOT or a key named like one
		"Not NOT:x",
		"env:prod AND Not NOT:x",
		"env:prod Or Not NOT:x",
		"Not Or env:prod",
		"env:prod AND Not Or x:y",
		// a key named like an operator, followed by IN
		"And in (a, b)",
		"Not in (a, b)",
		"x:1 AND And in (a, b)",
		// the upper-case spelling is no filter, or reads as another filter
		"env:dev Or (Not:x)",
		"Or(x)",
		"x:1 Or(Not:y)",
		"a:b And",
		"a:b Not",
		"And",
		"Or",
	} {
		t.Run(filter, func(t *testing.T) {
			query := "sum:app.requests{" + filter + "}"
			_, err := NewMetricQueryParser().Parse(query)
			assert.Error(t, err)
			_, err = NewMetricExpressionParser().Parse(query)
			assert.Error(t, err)
			_, err = NewMetricMonitorParser().Parse("avg(last_5m):" + query + " > 1")
			assert.Error(t, err)
			_, err = NewGenericParser().Parse(query)
			assert.Error(t, err)
		})
	}

	// the two exact witnesses of the review are refused by name
	for _, filter := range []string{"a:b Or In NOT IN (x)", "env:prod Or In (x)", "Not Or env:prod"} {
		_, err := NewMetricQueryParser().Parse("sum:app.requests{" + filter + "}")
		assert.ErrorIs(t, err, ErrAmbiguousKeyword, filter)
	}
}

// Test_Filter_KeywordWordsAwayFromKeywordsAreRead checks the filters with a
// mixed-case word that stands next to no other keyword word, or next to one in
// a filter that the upper-case spelling reads the same way.
func Test_Filter_KeywordWordsAwayFromKeywordsAreRead(t *testing.T) {
	cases := []struct{ filter, same string }{
		// an operator between two operands
		{"env:prod And Not method:check", "env:prod AND NOT method:check"},
		{"env:prod AND Not method:check", "env:prod AND NOT method:check"},
		{"(a:b OR NOT c:d) AND Not e:f", "(a:b OR NOT c:d) AND NOT e:f"},
		{"env:prod Or x:y", "env:prod OR x:y"},
		{"region In (a)", "region IN (a)"},
		{"region Not In (a)", "region NOT IN (a)"},
		// a value
		{"env:prod AND k:And", "env:prod AND k:And"},
	}
	for _, tc := range cases {
		t.Run(tc.filter, func(t *testing.T) {
			got, err := filterAST(t, tc.filter)
			require.NoError(t, err)
			want, err := filterAST(t, tc.same)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}

	// a mixed-case word that the upper-case spelling does not read as a key is
	// refused, so it is never a key
	for _, filter := range []string{"env:prod And:x", "a:b And:c", "Or:x, y:z"} {
		_, err := filterAST(t, filter)
		require.ErrorIs(t, err, ErrAmbiguousKeyword, filter)
	}
}

// Test_Filter_CallTerm checks a term written as a call, as in "exists(tag)": it
// is kept as written wherever a tag can stand, and the operators around it keep
// their meaning.
func Test_Filter_CallTerm(t *testing.T) {
	cases := []struct{ filter, printed string }{
		{"exists(tag)", "exists(tag)"},
		{"!exists(tag)", "!exists(tag)"},
		{"env:prod AND NOT exists(tag) AND host:a", "env:prod AND NOT exists(tag) AND host:a"},
		{"env:prod AND exists(tag)", "env:prod AND exists(tag)"},
		{"env:prod, exists(tag), host:a", "env:prod, exists(tag), host:a"},
		{"(exists(tag) OR env:dev) AND host:a", "(exists(tag) OR env:dev) AND host:a"},
		{"env:prod And Not exists(tag)", "env:prod AND NOT exists(tag)"},
		{"env:prod exists(tag)", "env:prod exists(tag)"},
		{"NOT exists(tag) AND env:prod", " NOT exists(tag) AND env:prod"},
	}
	for _, tc := range cases {
		t.Run(tc.filter, func(t *testing.T) {
			got, err := parseFilter(t, tc.filter)
			require.NoError(t, err)
			assert.Equal(t, tc.printed, got)
		})
	}

	filter, err := filterAST(t, "env:prod AND NOT exists(tag)")
	require.NoError(t, err)
	params := append([]*Param{filter.Left}, filter.Parameters...)
	require.Len(t, params, 3)
	require.NotNil(t, params[2].Call)
	assert.Equal(t, "exists", params[2].Call.Name)
	assert.False(t, params[2].Call.Negative)
	assert.Nil(t, params[2].BareTag)

	for _, filter := range []string{"exists()", "exists(tag", "exists(a, b)"} {
		t.Run("rejects "+filter, func(t *testing.T) {
			_, err := parseFilter(t, filter)
			require.Error(t, err)
		})
	}
}

// Test_Filter_CallTermKeepsItsIdentity checks that the name, its case and the
// argument, with a "*" or a "!" in it, are printed as written.
func Test_Filter_CallTermKeepsItsIdentity(t *testing.T) {
	for _, call := range []string{
		"exists(tag)", "exists(!tag)", "Exists(Zone)", "exists(*)", "exists(zone*)", "exists(!*)", "EXISTS(a.b)",
	} {
		for _, filter := range []string{call, "!" + call, "env:prod AND NOT " + call} {
			got, err := parseFilter(t, filter)
			require.NoError(t, err, filter)
			assert.Equal(t, strings.ReplaceAll(filter, " NOT ", " NOT "), strings.TrimSpace(got), filter)
		}
		ast, err := filterAST(t, call)
		require.NoError(t, err)
		require.NotNil(t, ast.Left.Call)
		assert.Equal(t, call, ast.Left.Call.Text())
	}
	upper, err := filterAST(t, "Exists(zone)")
	require.NoError(t, err)
	lower, err := filterAST(t, "exists(zone)")
	require.NoError(t, err)
	assert.NotEqual(t, upper, lower)
}
