package ddqp

import (
	"fmt"
	"strings"

	"github.com/alecthomas/participle/v2/lexer"
)

type MetricFilter struct {
	Pos lexer.Position

	Left       *Param   `(@@ | "*" )`
	Parameters []*Param `( @@* )`
}

func (mf *MetricFilter) String() string {
	return joinParams(append([]*Param{mf.Left}, mf.Parameters...))
}

// joinParams prints params in order. Two neighbouring params with no separator
// between them, such as "x:a" and "b" in "x:a b", are kept apart by a space so
// that they do not merge into one value when the output is parsed again.
func joinParams(params []*Param) string {
	var sb strings.Builder
	for i, p := range params {
		if i > 0 && p.Separator == nil && params[i-1].Separator == nil {
			sb.WriteString(" ")
		}
		sb.WriteString(p.String())
	}

	return sb.String()
}

// Param is one element of a filter. Code that walks the AST must handle every
// variant, including BareTag and Call.
type Param struct {
	GroupedFilter *GroupedFilter        ` "(" @@ ")"`
	Separator     *FilterValueSeparator `| @@`
	Call          *FilterCall           `| (?= "!"? "exists":Ident "(") @@`
	BareTag       *BareTag              `| (?= "!"? (Ident | FilterIdent | MixAnd | MixOr | MixNot | MixIn) ( "," | "}" | ")" | "AND":Ident | "OR":Ident | "and":Ident | "or":Ident | (MixAnd | MixOr) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*")) | EOF )) @@`
	SimpleFilter  *SimpleFilter         `| @@`
	Asterisk      bool                  `| @"*"`
}

func (p *Param) String() string {
	if p.Separator != nil {
		return p.Separator.String()
	}

	if p.GroupedFilter != nil {
		return p.GroupedFilter.String()
	}

	if p.Call != nil {
		return p.Call.String()
	}

	if p.BareTag != nil {
		return p.BareTag.String()
	}

	if p.Asterisk {
		return "*"
	}

	return p.SimpleFilter.String()
}

// FilterCall is a term written as a call with one argument, the plain form
// "exists(tag)" or "!exists(tag)". The parser does not give it a meaning: the
// call is kept as written. Arg is the tag key, with no "!", "*", quote or
// space. Raw holds the source text of the call itself, from the name to the
// closing parenthesis, with its case, so that two spellings that print alike
// stay apart. Raw is filled once the whole query has parsed.
type FilterCall struct {
	Pos lexer.Position

	Negative bool   `@"!"?`
	Name     string `@Ident`
	Arg      string `"(" @(Ident | FilterIdent | ColonWord | MixAnd | MixOr | MixNot | MixIn | Float | ":" | "." | "/")+ ")"`

	EndPos lexer.Position

	Raw string
}

// Text returns the call as written, without the "!" in front of it.
func (fc *FilterCall) Text() string {
	return fc.Raw
}

// String renders the current fields; Text preserves the original spelling.
func (fc *FilterCall) String() string {
	call := fc.Name + "(" + fc.Arg + ")"
	if fc.Negative {
		return "!" + call
	}
	return call
}

// BareTag is a tag with no value, such as "c" or "!c" in {c, !d}. A template
// variable such as "$env" is also a bare tag.
type BareTag struct {
	Negative bool   `@"!"?`
	Key      string `@(Ident | FilterIdent | MixAnd | MixOr | MixNot | MixIn)`
}

func (bt *BareTag) String() string {
	if bt.Negative {
		return fmt.Sprintf("!%s", bt.Key)
	}

	return bt.Key
}

// SimpleFilter is a key, a separator and a value, as in "env:prod".
//
// A colon may be followed by no value, as in "k:" in {k:, !x:}. The empty value
// is taken only when the colon is followed by a comma, "}", ")", the end of
// input or an AND, OR or NOT that stands apart from it. FilterValue is then nil
// and IsEmpty reports true, which keeps "k:" apart from the bare tag "k". Every
// other separator needs a value.
type SimpleFilter struct {
	Negative        bool             `@"!"?`
	FilterKey       string           `@(Ident | MixAnd | MixOr | MixNot | MixIn)`
	FilterSeparator *FilterSeparator `( (?= ":" ( "," | "}" | ")" | EOF | "AND":Ident | "OR":Ident | "NOT":Ident | "and":Ident | "or":Ident | "not":Ident )) @@ | @@`
	FilterValue     *FilterValue     `@@ )`
}

func (sf *SimpleFilter) String() string {
	// TODO: Negative
	base := fmt.Sprintf("%s%s%s", sf.FilterKey, sf.FilterSeparator.String(), sf.FilterValue.String())

	if sf.Negative {
		return fmt.Sprintf("!%s", base)
	}

	return base
}

type GroupedFilter struct {
	Parameters []*Param `@@+`
}

func (gf *GroupedFilter) String() string {
	return fmt.Sprintf("(%s)", joinParams(gf.Parameters))
}

type FilterSeparator struct {
	Colon        bool `@":"`
	GreaterThan  bool `| @":>"`
	LessThan     bool `| @":<"`
	GreaterEqual bool `| @":>="`
	LessEqual    bool `| @":<="`
	Regex        bool `| @":~"`
	In           bool `| @("IN" | "in") | (?= MixIn (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) @MixIn`
	NotIn        bool `| @("NOT" "IN" | "not" "in") | (?= ("NOT" | "not" | MixNot) ("IN" | "in" | MixIn) "(") @(("NOT" | "not" | MixNot) ("IN" | "in" | MixIn))`
	Not          bool `| @("NOT" | "not") | (?= MixNot (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*"))) @MixNot`
	AndNot       bool `| @("AND" "NOT" | "and" "not")`
	OrNot        bool `| @("OR" "NOT" | "or" "not")`
}

func (fs *FilterSeparator) String() string {
	if fs.Colon {
		return ":"
	}

	if fs.GreaterThan {
		return ":>"
	}

	if fs.LessThan {
		return ":<"
	}

	if fs.GreaterEqual {
		return ":>="
	}

	if fs.LessEqual {
		return ":<="
	}

	if fs.Regex {
		return ":~"
	}

	if fs.In {
		return " IN "
	}

	if fs.Not {
		return " NOT "
	}

	if fs.AndNot {
		return " AND NOT "
	}

	if fs.OrNot {
		return " OR NOT "
	}

	return " NOT IN "
}

type FilterKey struct {
	Negative bool   `@"!"?`
	Key      string `@Ident`
}

func (fk *FilterKey) String() string {
	if fk.Negative {
		return fmt.Sprintf("!%s", fk.Key)
	}

	return fk.Key
}

// FilterValue is the value of a SimpleFilter: a single value or a non-empty
// list in parentheses.
type FilterValue struct {
	SimpleValue *Value   `@@`
	ListValue   []*Value `| "(" @@+ ")"`
}

// IsEmpty reports whether the filter has no value, as in "k:". It is safe to
// call on a nil FilterValue.
func (fv *FilterValue) IsEmpty() bool {
	return fv == nil || fv.SimpleValue == nil && len(fv.ListValue) == 0
}

func (fv *FilterValue) String() string {
	if fv.IsEmpty() {
		return ""
	}

	if len(fv.ListValue) == 0 {
		return fv.SimpleValue.String()
	}

	var list strings.Builder
	list.WriteByte('(')
	previousItem := false
	for _, v := range fv.ListValue {
		item := v.Separator == nil
		if previousItem && item {
			list.WriteByte(' ')
		}
		list.WriteString(v.String())
		previousItem = item
	}
	list.WriteByte(')')
	return list.String()
}

// Value is a single filter value. A value may contain colons, as in
// "prefix:or", "https://example.com/x" and "::1". Identifier and Wildcard share
// the same colon rules, so keep them in sync.
type Value struct {
	Separator  *FilterValueSeparator ` @@`
	Boolean    *Bool                 `|  @("true"|"false")`
	Identifier *string               `| @"!"? ( @(Ident | ColonWord | MixAnd | MixOr | MixNot | MixIn) | @":"+ ( (?! "AND":Ident | "OR":Ident | "NOT":Ident | "IN":Ident | "and":Ident | "or":Ident | "not":Ident | "in":Ident) @(Ident | FilterIdent | "*" | ColonWord | MixAnd | MixOr | MixNot | MixIn) )? ) ( @"." @Ident | @":"+ ( (?! "AND":Ident | "OR":Ident | "NOT":Ident | "IN":Ident | "and":Ident | "or":Ident | "not":Ident | "in":Ident) @(Ident | FilterIdent | "*" | ColonWord | MixAnd | MixOr | MixNot | MixIn) )? )*`
	Str        *string               `| @(String)`
	Number     *float64              `| @(Float|Int)`
	Wildcard   *string               `| @(FilterIdent|'*') ( @":"+ ( (?! "AND":Ident | "OR":Ident | "NOT":Ident | "IN":Ident | "and":Ident | "or":Ident | "not":Ident | "in":Ident) @(Ident | FilterIdent | "*" | ColonWord | MixAnd | MixOr | MixNot | MixIn) )? )*`
}

func (v *Value) String() string {
	if v.Boolean != nil {
		return v.Boolean.String()
	}

	if v.Number != nil {
		return formatFloatNoExp(*v.Number)
	}

	if v.Identifier != nil {
		return *v.Identifier
	}

	if v.Separator != nil {
		return v.Separator.String()
	}

	if v.Wildcard != nil {
		return *v.Wildcard
	}

	return *v.Str
}

// An operator word in a mix of cases, as in the "And" of "a:b And c:d", comes
// from the lexer as MixAnd, MixOr, MixNot or MixIn when it stands where an
// operator could: the lexer only reads what stands before it. The grammar
// decides what it is from what follows, with the lookaheads below. The tags
// repeat these four parts, which Go does not let a tag share:
//
//   - START: a token that can begin an operand: a word, a string, a number, a
//     "!", a "(" or a "*".
//   - A word is a key when it is followed by a colon or a comparison, by an
//     IN with a value or a list after it, by NOT IN, or by a NOT that is followed
//     by a colon, as in "And:x", "And IN (x)" and "Not NOT:x". It is also a key
//     in "And NOT x y", where the NOT separator and the value x leave y over.
//   - A word that is not a key is the operator when START follows it, and a
//     bare tag or a value when it does not, as in "{a:b And}". A NOT followed
//     by an AND or an OR is a bare tag, as in "{Not OR x:y}".
//   - "AND NOT" and "OR NOT" are one separator when either word is mixed.
//
// A key, a value, a bare tag or a list item accepts the four types as an
// ordinary word.
//
// The grammar alone cannot make every such choice the same as for the upper-case
// spelling, so the parsers check the result: when a filter has a keyword word
// in a mix of cases, it is also parsed with that word in upper case, and it is
// refused with ErrAmbiguousKeyword unless the two trees agree. When the
// upper-case spelling is no filter, the filter is taken only if no mixed-case
// word stands next to another keyword word. See parseKeywordSafe.

type FilterValueSeparator struct {
	Comma  bool ` @","`
	AndNot bool `| @("AND":Ident "NOT":Ident | "and":Ident "not":Ident) | (?= ("AND":Ident MixNot | MixAnd ("NOT":Ident | MixNot)) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*")) (?! (("IN":Ident | "in":Ident | MixIn (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*" | ":" | ":>" | ":<" | ":>=" | ":<=" | ":~")))) (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | MixAnd | MixOr) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*"))) (?! ("NOT":Ident | "not":Ident) (":" | ":>" | ":<" | ":>=" | ":<=" | ":~")) (?! (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | "NOT":Ident | "not":Ident | "IN":Ident | "in":Ident | MixAnd | MixOr | MixNot | MixIn)) (Ident | FilterIdent | MixIn) (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | "NOT":Ident | "not":Ident | "IN":Ident | "in":Ident | MixAnd | MixOr | MixNot | MixIn)) (Ident | FilterIdent))) @(("AND":Ident MixNot | MixAnd ("NOT":Ident | MixNot)))`
	And    bool `| @("AND":Ident | "and":Ident) | (?= MixAnd (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*")) (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~" | ("IN":Ident | "in":Ident | MixIn (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*" | ":" | ":>" | ":<" | ":>=" | ":<=" | ":~")) | ("NOT":Ident | "not":Ident | MixNot) (("IN":Ident | "in":Ident | MixIn (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*" | ":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) | ("NOT":Ident | "not":Ident) (":" | ":>" | ":<" | ":>=" | ":<=" | ":~") | ("NOT":Ident | "not":Ident) (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | "NOT":Ident | "not":Ident | "IN":Ident | "in":Ident | MixAnd | MixOr | MixNot | MixIn)) (Ident | FilterIdent | MixIn) (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | "NOT":Ident | "not":Ident | "IN":Ident | "in":Ident | MixAnd | MixOr | MixNot | MixIn)) (Ident | FilterIdent)))) @MixAnd`
	OrNot  bool `| @("OR":Ident "NOT":Ident | "or":Ident "not":Ident) | (?= ("OR":Ident MixNot | MixOr ("NOT":Ident | MixNot)) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*")) (?! (("IN":Ident | "in":Ident | MixIn (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*" | ":" | ":>" | ":<" | ":>=" | ":<=" | ":~")))) (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | MixAnd | MixOr) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*"))) (?! ("NOT":Ident | "not":Ident) (":" | ":>" | ":<" | ":>=" | ":<=" | ":~")) (?! (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | "NOT":Ident | "not":Ident | "IN":Ident | "in":Ident | MixAnd | MixOr | MixNot | MixIn)) (Ident | FilterIdent | MixIn) (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | "NOT":Ident | "not":Ident | "IN":Ident | "in":Ident | MixAnd | MixOr | MixNot | MixIn)) (Ident | FilterIdent))) @(("OR":Ident MixNot | MixOr ("NOT":Ident | MixNot)))`
	Or     bool `| @("OR":Ident | "or":Ident) | (?= MixOr (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*")) (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~" | ("IN":Ident | "in":Ident | MixIn (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*" | ":" | ":>" | ":<" | ":>=" | ":<=" | ":~")) | ("NOT":Ident | "not":Ident | MixNot) (("IN":Ident | "in":Ident | MixIn (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*" | ":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) | ("NOT":Ident | "not":Ident) (":" | ":>" | ":<" | ":>=" | ":<=" | ":~") | ("NOT":Ident | "not":Ident) (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | "NOT":Ident | "not":Ident | "IN":Ident | "in":Ident | MixAnd | MixOr | MixNot | MixIn)) (Ident | FilterIdent | MixIn) (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | "NOT":Ident | "not":Ident | "IN":Ident | "in":Ident | MixAnd | MixOr | MixNot | MixIn)) (Ident | FilterIdent)))) @MixOr`
	In     bool `| @("IN":Ident | "in":Ident)`
	Not    bool `| @("NOT":Ident | "not":Ident) | (?= MixNot (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*")) (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~" | ("IN":Ident | "in":Ident | MixIn (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*" | ":" | ":>" | ":<" | ":>=" | ":<=" | ":~")) | ("NOT":Ident | "not":Ident | MixNot) (("IN":Ident | "in":Ident | MixIn (?! (":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*" | ":" | ":>" | ":<" | ":>=" | ":<=" | ":~"))) | ("NOT":Ident | "not":Ident) (":" | ":>" | ":<" | ":>=" | ":<=" | ":~") | ("NOT":Ident | "not":Ident) (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | "NOT":Ident | "not":Ident | "IN":Ident | "in":Ident | MixAnd | MixOr | MixNot | MixIn)) (Ident | FilterIdent | MixIn) (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | "NOT":Ident | "not":Ident | "IN":Ident | "in":Ident | MixAnd | MixOr | MixNot | MixIn)) (Ident | FilterIdent))) (?! ("AND":Ident | "and":Ident | "OR":Ident | "or":Ident | MixAnd | MixOr) (?= (Ident | FilterIdent | String | Float | Int | MixAnd | MixOr | MixNot | MixIn | "!" | "(" | "*")))) @MixNot`
}

func (fvs *FilterValueSeparator) String() string {
	if fvs.Comma {
		return ", "
	}

	if fvs.And {
		return " AND "
	}

	if fvs.Or {
		return " OR "
	}

	if fvs.AndNot {
		return " AND NOT "
	}

	if fvs.OrNot {
		return " OR NOT "
	}

	if fvs.Not {
		return " NOT "
	}

	return " IN "
}
