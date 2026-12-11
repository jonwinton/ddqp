package ddqp

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test_Filter_EveryMixedCaseSequenceIsReadLikeItsUpperCaseTwinOrRefused puts
// the words of a filter in every order, with each keyword word in upper case
// and in a mix of cases, and checks the outcome of the parser for each filter
// that has a word in a mix of cases:
//
//   - a filter that the parser takes has an upper-case spelling that parses to
//     the same tree, apart from the case of the keyword words;
//   - any other filter is refused with ErrAmbiguousKeyword.
func Test_Filter_EveryMixedCaseSequenceIsReadLikeItsUpperCaseTwinOrRefused(t *testing.T) {
	atoms := []string{"a:b", "k:", "x", "Or", "OR", "And", "Not", "NOT", "In", "IN", "(x)", "y:z", "!x", "(Not:x)"}
	parser := NewMetricQueryParser()
	counts := map[string]int{}

	var walk func(words []string)
	walk = func(words []string) {
		if len(words) > 0 {
			checkMixedSequence(t, parser, strings.Join(words, " "), counts)
		}
		if len(words) == 4 {
			return
		}
		for _, atom := range atoms {
			walk(append(append([]string{}, words...), atom))
		}
	}
	walk(nil)

	assert.Positive(t, counts["same as the twin"])
	assert.Positive(t, counts["refused"])
}

func checkMixedSequence(t *testing.T, parser *MetricQueryParser, filter string, counts map[string]int) {
	t.Helper()
	query := "sum:m{" + filter + "}"
	twinQuery, mixed, _ := upperTwin(query, nil)
	if !mixed {
		return
	}
	raw, rawErr := parser.parser.ParseString("", query)
	_, err := parser.Parse(query)
	if rawErr != nil {
		require.Error(t, err, filter)
		require.False(t, errors.Is(err, ErrAmbiguousKeyword), filter)
		return
	}
	twin, twinErr := parser.parser.ParseString("", twinQuery)
	if err != nil {
		require.ErrorIs(t, err, ErrAmbiguousKeyword, filter)
		require.True(t, twinErr != nil || !sameApartFromKeywordCase(reflect.ValueOf(raw), reflect.ValueOf(twin)), "refused with the same tree as its twin: %s", filter)
		counts["refused"]++
		return
	}
	require.NoError(t, twinErr, "taken with no reading of the upper-case twin: %s", filter)
	require.True(t, sameApartFromKeywordCase(reflect.ValueOf(withoutPositions(raw)), reflect.ValueOf(withoutPositions(twin))), filter)
	counts["same as the twin"]++
}
