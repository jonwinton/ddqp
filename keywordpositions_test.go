package ddqp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// keywordSpellings are the operator words in mixed case. The lexer reads the
// all-upper and all-lower spellings by their value, so these are the ones that
// need the place of the word to decide what it is.
var keywordSpellings = []string{
	"And", "aND", "Or", "oR", "Not", "nOT", "In", "iN",
}

// wordTemplates put %s where a key, a value, a bare tag or a list item stands.
// A word spelled like an operator in any of these places is an ordinary word:
// the filter reads like the same filter with any other word there.
var wordTemplates = []string{
	// keys
	"%s:x", "!%s:x", "a:b AND %s:x", "a:b, %s:x", "a:b %s:x", "%s:x, y:z",
	"%s IN (x)", "%s NOT IN (x)", "a:b AND %s IN (x, y)", "a:b, !%s IN (x)",
	// values
	"k:%s", "k:>%s", "k:%s, l:m", "k:%s AND l:m", "k:%s OR l:m", "!k:%s",
	"k:(%s)", "k:(a, %s)", "k:(%s, a)", "a:b AND k:%s", "k:a:%s",
	// bare tags
	"%s", "%s, a", "a, %s", "a, %s, b", "!%s", "a:b, !%s", "a:b AND %s",
	"a:b OR %s", "%s OR env:prod", "%s AND env:prod", "env:prod OR %s",
	"%s OR %s",
	// list items
	"k IN (%s)", "k IN (%s, a)", "k IN (a, %s)", "k IN (a, %s, b)",
	"k NOT IN (%s, a)", "k NOT IN (a, %s)",
}

// A word spelled like an operator is refused when the filter does not read the
// same with the upper-case spelling. Every other filter is read.
func Test_Filter_KeywordSpelledWordKeepsItsPlace(t *testing.T) {
	const plain = "zzz"
	accepted, refused := 0, 0
	defer func() {
		assert.Positive(t, accepted)
		assert.Positive(t, refused)
	}()
	for _, word := range keywordSpellings {
		for _, tmpl := range wordTemplates {
			filter := strings.ReplaceAll(tmpl, "%s", word)
			t.Run(filter, func(t *testing.T) {
				got, err := parseFilter(t, filter)
				if refusedMixedCase(t, filter, err) {
					refused++
					return
				}
				require.NoError(t, err)
				accepted++
				want, err := parseFilter(t, strings.ReplaceAll(tmpl, "%s", plain))
				require.NoError(t, err)
				assert.Equal(t, strings.ReplaceAll(want, plain, word), got)
			})
		}
	}
}

// operatorCase puts each spelling of its words where an operator stands: after
// an operand, or in front of the operand it negates. The filter reads like the
// one with the upper-case operator. %s is the word.
type operatorCase struct {
	template string
	words    []string
}

var (
	andOrWords = []string{"And", "aND", "Or", "oR"}
	notWords   = []string{"Not", "nOT"}
	inWords    = []string{"In", "iN"}
)

var operatorCases = []operatorCase{
	{"a:b %s c:d", andOrWords},
	{"a:b %s c:d, e:f", andOrWords},
	{"k:v %s !c:d", andOrWords},
	{"(a:b) %s c:d", andOrWords},
	{"a:b %s (c:d)", andOrWords},
	{"a:b %s *", andOrWords},
	{"$v %s a:b", andOrWords},
	{"a:b %s Not c:d", andOrWords},
	{"k:(a %s b)", andOrWords},
	{"k:a %s l:b %s m:c", andOrWords},
	{"region IN (a, b) %s c:d", andOrWords},
	{"a:b %s c:d", notWords},
	{"k:v %s !c:d", notWords},
	{"%s a:b", notWords},
	{"(%s a:b)", notWords},
	{"k:(%s a)", notWords},
	{"a:b AND %s c:d", notWords},
	{"a:b OR %s c:d", notWords},
	{"a:b, %s c:d", notWords},
	{"a:b And %s c:d", notWords},
	{"region %s (a, b)", inWords},
	{"a:b AND region %s (a, b)", inWords},
	{"a:b, region %s (a, b)", inWords},
	{"region NOT %s (a, b)", inWords},
	{"region Not %s (a, b)", inWords},
}

func Test_Filter_KeywordSpelledOperatorIsOperator(t *testing.T) {
	accepted := 0
	defer func() { assert.Positive(t, accepted) }()
	for _, tc := range operatorCases {
		for _, word := range tc.words {
			filter := strings.ReplaceAll(tc.template, "%s", word)
			upper := strings.ReplaceAll(tc.template, "%s", strings.ToUpper(word))
			if strings.Contains(tc.template, "Not c:d") || strings.Contains(tc.template, "Not %s") {
				upper = strings.ReplaceAll(upper, "Not", "NOT")
			}
			t.Run(filter, func(t *testing.T) {
				want, err := parseFilter(t, upper)
				require.NoError(t, err)
				got, err := parseFilter(t, filter)
				if refusedMixedCase(t, filter, err) {
					return
				}
				require.NoError(t, err)
				accepted++
				assert.Equal(t, want, got)
				// the operator is read, so the filter has no word named like it
				assert.NotContains(t, got, word)
			})
		}
	}
}
