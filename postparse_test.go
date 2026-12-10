package ddqp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test_Filter_CallTermKeepsItsSourceSpelling checks that Text returns the call
// as it was written, also for spellings whose parts print alike.
func Test_Filter_CallTermKeepsItsSourceSpelling(t *testing.T) {
	for _, call := range []string{
		"exists(tag)", "exists(!tag)", "exists(!!tag)", "exists(+1)", "exists(1)", "exists(.5)", "exists(0.5)",
		"exists( tag )", "Exists(Zone)", "exists(a.b)", "exists(1e3)", "exists(-1)", "exists('x')",
	} {
		for _, filter := range []string{call, "!" + call, "env:prod AND NOT " + call, "env:prod AND ! " + call} {
			t.Run(filter, func(t *testing.T) {
				mq, err := NewMetricQueryParser().Parse("sum:m{" + filter + "}")
				require.NoError(t, err)
				params := append([]*Param{mq.Query.Filters.Left}, mq.Query.Filters.Parameters...)
				found := 0
				for _, p := range params {
					if p.Call != nil {
						assert.Equal(t, call, p.Call.Text())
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
	mq, err := NewMetricQueryParser().Parse("sum:m{env:prod And Not exists(!!tag)}")
	require.NoError(t, err)
	last := mq.Query.Filters.Parameters[len(mq.Query.Filters.Parameters)-1]
	require.NotNil(t, last.Call)
	assert.Equal(t, "exists(!!tag)", last.Call.Text())
}
