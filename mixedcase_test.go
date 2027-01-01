package ddqp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parseFilter parses "sum:app.requests{filter}" with every parser and returns
// the filter as the query parser prints it. It fails the test when the parsers
// disagree with each other.
func parseFilter(t *testing.T, filter string) (printed string, err error) {
	t.Helper()
	query := "sum:app.requests{" + filter + "}"
	mq, err := NewMetricQueryParser().Parse(query)
	if err != nil {
		_, errExpr := NewMetricExpressionParser().Parse(query)
		require.Error(t, errExpr)
		_, errMonitor := NewMetricMonitorParser().Parse("avg(last_5m):" + query + " > 1")
		require.Error(t, errMonitor)
		return "", err
	}
	me, err := NewMetricExpressionParser().Parse(query)
	require.NoError(t, err)
	assert.Equal(t, mq.String(), me.String())
	mm, err := NewMetricMonitorParser().Parse("avg(last_5m):" + query + " > 1")
	require.NoError(t, err)
	assert.Equal(t, withoutPositions(filterOf(mq)), withoutPositions(filterOf(mm.MetricQuery)))
	return mq.Query.Filters.String(), nil
}

// Test_Filter_MixedCaseOperators checks that an operator in any mix of upper
// and lower case, as in "a:b And c:d", reads like the upper-case operator.
// Datadog accepts them alike.
func Test_Filter_MixedCaseOperators(t *testing.T) {
	cases := []struct{ mixed, upper string }{
		{"env:prod And region:us", "env:prod AND region:us"},
		{"env:prod ANd region:us", "env:prod AND region:us"},
		{"env:prod aND region:us", "env:prod AND region:us"},
		{"region:us Or region:eu", "region:us OR region:eu"},
		{"region:us oR region:eu", "region:us OR region:eu"},
		{"env:prod AND Not region:us", "env:prod AND NOT region:us"},
		{"env:prod And Not region:us", "env:prod AND NOT region:us"},
		{"env:prod and Not region:us", "env:prod and NOT region:us"},
		{"env:prod AND nOt region:us", "env:prod AND NOT region:us"},
		{"region:us Or Not env:dev", "region:us OR NOT env:dev"},
		{"env:prod Not region:us", "env:prod NOT region:us"},
		{"Not env:dev", "NOT env:dev"},
		{"env:prod, Not region:us", "env:prod, NOT region:us"},
		{"env:prod AND Not (a:1 AND b:2)", "env:prod AND NOT (a:1 AND b:2)"},
		{"region In (us, eu)", "region IN (us, eu)"},
		{"region iN (us, eu)", "region IN (us, eu)"},
		{"env:prod And region In (us, eu)", "env:prod AND region IN (us, eu)"},
		{"region Not In (us)", "region NOT IN (us)"},
		{"region Not in (us)", "region NOT IN (us)"},
		{"region NOT In (us)", "region NOT IN (us)"},
		{"region NOT in (us)", "region NOT IN (us)"},
		{"region not IN (us)", "region NOT IN (us)"},
		{"region not In (us)", "region NOT IN (us)"},
		{"(a:1 And b:2) Or c:3", "(a:1 AND b:2) OR c:3"},
		{"a:1 And (b:2 Or c:3)", "a:1 AND (b:2 OR c:3)"},
		{"k:a Or l:Or", "k:a OR l:Or"},
		{"$env And a:b", "$env AND a:b"},
		{"a:b And !$env", "a:b AND !$env"},
		{"a:b And k:$env", "a:b AND k:$env"},
		{"a:b And *", "a:b AND *"},
		{"k:(a And b)", "k:(a AND b)"},
		{"k:(a Or b)", "k:(a OR b)"},
		{"k:(Not a)", "k:(NOT a)"},
		{"region:And Or env:prod", "region:And OR env:prod"},
		{"region:Not And env:prod", "region:Not AND env:prod"},
	}
	for _, tc := range cases {
		t.Run(tc.mixed, func(t *testing.T) {
			got, err := parseFilter(t, tc.mixed)
			require.NoError(t, err)
			want, err := parseFilter(t, tc.upper)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}

	// the printed form reads the same as the upper-case text
	got, err := parseFilter(t, "env:prod And Not region:us Or zone IN (a, b)")
	require.NoError(t, err)
	assert.Equal(t, "env:prod AND NOT region:us OR zone IN (a, b)", got)
}

// Test_Filter_MixedCaseKeywordsStayValues checks that a value spelled like an
// operator, in a mix of cases, reads as a value when the upper-case spelling
// reads the same.
func Test_Filter_MixedCaseKeywordsStayValues(t *testing.T) {
	cases := []struct{ filter, printed string }{
		{"region:And", "region:And"},
		{"region:Or", "region:Or"},
		{"region:Not", "region:Not"},
		{"region:In", "region:In"},
		{"env:prod And region:And", "env:prod AND region:And"},
		{"region:And, env:Or", "region:And, env:Or"},
		{"k:in And l:c", "k:in AND l:c"},
		{"a:b, !And", "a:b, !And"},
		// without a list, NOT followed by "in" is read as it always was
		{"k NOT in", "k NOT  IN "},
		{"k not IN", "k NOT  IN "},
	}
	for _, tc := range cases {
		t.Run(tc.filter, func(t *testing.T) {
			got, err := parseFilter(t, tc.filter)
			require.NoError(t, err)
			assert.Equal(t, tc.printed, got)
		})
	}
}

// Test_Filter_MixedCaseKeywordWordsAreRefusedWhenTheTwinDiffers checks the
// filters in which a key, a list item or a bare tag is spelled like an operator
// in a mix of cases. The upper-case spelling is an operator, or no filter, so
// the parser does not read the word as a name.
func Test_Filter_MixedCaseKeywordWordsAreRefusedWhenTheTwinDiffers(t *testing.T) {
	for _, filter := range []string{
		"region:>And",
		"And:x", "Or:x, y:z", "Not:x", "In:x", "a:b And:c", "a:b, And:c",
		"k IN (And, Or, Not, In)", "k IN (a, And, b)", "k NOT IN (And, Or)", "k not in (a, Not)", "k:(a, And)",
		"And", "Not", "a, And, b", "And, Or, Not, In", "a:b And", "a:b And, c:d", "a:b Not",
	} {
		t.Run(filter, func(t *testing.T) {
			_, err := parseFilter(t, filter)
			require.ErrorIs(t, err, ErrAmbiguousKeyword)
		})
	}
}

// Test_Filter_MixedCaseNotAnOperator checks that words that only contain an
// operator are rejected as before.
func Test_Filter_MixedCaseNotAnOperator(t *testing.T) {
	for _, filter := range []string{
		"a:b XAND c:d",
		"a:b ANDX c:d",
		"a:b Andy c:d",
		"a:b Orange c:d",
		"a:b Nothing c:d",
		"a:b Inn c:d",
		"a:b And-c c:d",
		"a:b And* c:d",
	} {
		t.Run(filter, func(t *testing.T) {
			_, err := parseFilter(t, filter)
			require.Error(t, err)
		})
	}
}
