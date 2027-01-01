package ddqp

import (
	"errors"
	"io"
	"regexp"
	"strings"

	"github.com/alecthomas/participle/v2/lexer"
)

// stringPattern is the pattern of the String token, a quoted literal.
const stringPattern = `"(\\"|[^"])*"|'[^']*'`

var stringLiteral = regexp.MustCompile(stringPattern)

// ErrQuotedLineBreak is returned for an input where a quoted literal holds a line
// break (LF or CR). The parsers read a line break as a space, which would change
// the literal, so such an input is refused as a whole.
var ErrQuotedLineBreak = errors.New("ddqp: a quoted literal must not contain a line break")

// refuseQuotedLineBreak checks the raw input, before any line break is
// normalized. A quote can only start a token, so the literals found here are the
// String tokens the lexer reads.
func refuseQuotedLineBreak(raw string) error {
	if !strings.ContainsAny(raw, "\n\r") {
		return nil
	}
	for _, lit := range stringLiteral.FindAllString(raw, -1) {
		if strings.ContainsAny(lit, "\n\r") {
			return ErrQuotedLineBreak
		}
	}
	return nil
}

// lexRules returns the token rules shared by every lexer state.
//
// afterOperand is the action for every token except ")" and "}", which use
// afterClose. In the "AfterClose" state it pops back to "Root".
func lexRules(afterOperand, afterClose lexer.Action) []lexer.Rule {
	return []lexer.Rule{
		{Name: "String", Pattern: stringPattern, Action: afterOperand},
		{Name: "SpaceAggregatorCondition", Pattern: `v:[ \t]*v[ \t]*[<>=]+[ \t]*-?([0-9]*[.])?[0-9]+`, Action: afterOperand},
		{Name: "ComparisonOperator", Pattern: `:>[=]?|:<[=]?|:~`, Action: afterOperand},
		{Name: "Ident", Pattern: `[a-zA-Z0-9_][\w\d\-\*\./$]*`, Action: afterOperand},
		{Name: "FilterIdent", Pattern: `[*/$-][\w\d*\-\.\/$]+`, Action: afterOperand},
		{Name: "Float", Pattern: `[+-]?([0-9]*[.])?[0-9]+`, Action: afterOperand},
		{Name: "Int", Pattern: `\d+`, Action: afterOperand},
		{Name: "Close", Pattern: `[)}]`, Action: afterClose},
		{Name: "Punct", Pattern: `[-[!@#$%^&*()+_={}\|:;"'<,>.?\/]|]`, Action: afterOperand},
		{Name: "EOL", Pattern: `[\n\r]+`},
		{Name: "whitespace", Pattern: `[ \t]+`},
	}
}

// This is the primary lexer for all parsers.
//
// After a closing ")" or "}" the lexer is in the "AfterClose" state, where
// a "*", "/", "+" or "-" is always an operator. Without it an operator glued
// to the next operand, such as the "*100" in "(a{*}) *100", would lex as one
// FilterIdent or Float token and lose the operand.
var statefulLex = lexer.MustStateful(lexer.Rules{
	"Root": lexRules(nil, lexer.Push("AfterClose")),
	"AfterClose": append(
		[]lexer.Rule{{Name: "Operator", Pattern: `[*/+-]`, Action: lexer.Pop()}},
		lexRules(lexer.Pop(), nil)...,
	),
})

// colonWordName is the token type of an AND, OR, NOT or IN, in any mix of upper
// and lower case, that directly follows a colon inside a filter, as in the
// value "prefix:or". Such a word is part of a value. A word set apart by
// whitespace, as in "x:a OR y:b", is an operator and stays an Ident.
const colonWordName = "ColonWord"

// The token types of an operator word in a mix of upper and lower case, as in
// the "And" of "a:b And c:d". The lexer marks such a word where an operator
// could stand, and leaves it to the grammar to decide whether it is the
// operator or a key, a value or a bare tag spelled like one. The all-upper and
// all-lower spellings are plain words the grammar reads by their value.
const (
	mixedAndName = "MixAnd"
	mixedOrName  = "MixOr"
	mixedNotName = "MixNot"
	mixedInName  = "MixIn"
)

var mixedWordNames = []string{mixedAndName, mixedOrName, mixedNotName, mixedInName}

// lex is the primary lexer for all parsers. It wraps statefulLex and retypes
// the operator words that touch a preceding colon inside "{...}".
var lex lexer.Definition = lexDef

var lexDef = newColonWordDefinition(statefulLex)

// lexSymbols holds the token types the lexer wrapper needs. They are looked up
// once, when the lexer is defined, and only read after that.
type lexSymbols struct {
	ident, punct, closeTok, filterID, str, num, colonWord lexer.TokenType
	// mixedTypes maps AND, OR, NOT and IN to the token type of that word in a
	// mix of cases, and mixedOps maps it back.
	mixedTypes map[string]lexer.TokenType
	mixedOps   map[lexer.TokenType]string
}

type colonWordDefinition struct {
	lexer.Definition
	syms lexSymbols
}

func newColonWordDefinition(inner lexer.Definition) colonWordDefinition {
	d := colonWordDefinition{Definition: inner}
	all := d.Symbols()
	d.syms = lexSymbols{
		ident:      all["Ident"],
		punct:      all["Punct"],
		closeTok:   all["Close"],
		filterID:   all["FilterIdent"],
		str:        all["String"],
		num:        all["Float"],
		colonWord:  all[colonWordName],
		mixedTypes: map[string]lexer.TokenType{},
		mixedOps:   map[lexer.TokenType]string{},
	}
	for _, name := range mixedWordNames {
		op := operatorOf(strings.TrimPrefix(name, "Mix"))
		d.syms.mixedTypes[op] = all[name]
		d.syms.mixedOps[all[name]] = op
	}
	return d
}

func (d colonWordDefinition) Symbols() map[string]lexer.TokenType {
	symbols := map[string]lexer.TokenType{}
	next := lexer.TokenType(0)
	for name, t := range d.Definition.Symbols() {
		symbols[name] = t
		if t >= next {
			next = t + 1
		}
	}
	symbols[colonWordName] = next
	for i, name := range mixedWordNames {
		symbols[name] = next + 1 + lexer.TokenType(i)
	}
	return symbols
}

func (d colonWordDefinition) Lex(filename string, r io.Reader) (lexer.Lexer, error) {
	inner, err := d.Definition.Lex(filename, r)
	if err != nil {
		return nil, err
	}
	return d.wrap(inner), nil
}

func (d colonWordDefinition) LexString(filename string, s string) (lexer.Lexer, error) {
	inner, err := d.Definition.(lexer.StringDefinition).LexString(filename, s)
	if err != nil {
		return nil, err
	}
	return d.wrap(inner), nil
}

func (d colonWordDefinition) wrap(inner lexer.Lexer) lexer.Lexer {
	return &colonWordLexer{
		inner:      inner,
		ident:      d.syms.ident,
		punct:      d.syms.punct,
		closeTok:   d.syms.closeTok,
		filterID:   d.syms.filterID,
		str:        d.syms.str,
		num:        d.syms.num,
		colonWord:  d.syms.colonWord,
		mixed:      d.syms.mixedTypes,
		mixedNames: d.syms.mixedOps,
	}
}

type colonWordLexer struct {
	inner                  lexer.Lexer
	ident, punct, closeTok lexer.TokenType
	colonWord, filterID    lexer.TokenType
	str, num               lexer.TokenType
	// pending holds tokens that were read ahead and not yet returned.
	pending      []lexer.Token
	openParens   int
	depth        int
	prevColon    bool
	prevColonEnd int
	// prev is the last token returned, prev2 and prev3 the ones before it,
	// and started says whether there is a prev.
	prev, prev2, prev3 lexer.Token
	started            bool
	// mixed maps AND, OR, NOT and IN to the token type of that word in a mix
	// of cases, and mixedNames maps it back. Both are shared and read only.
	mixed      map[string]lexer.TokenType
	mixedNames map[lexer.TokenType]string

	// The fields below tell a tag separator from any other colon. A colon is
	// a plain tag separator when it follows a tag key: a word at the start of
	// a tag, after "{", ",", "!", "AND", "OR", "NOT" or a grouping "(". A
	// colon inside a value, such as the second one in "k:a:b", after a
	// comparison, as in "k:>a:b", or inside an IN list or the "(" that follows
	// a value, as in "k:IN (a:b)", is not.
	//
	// keyPos is true when the next word starts a tag. keyCand is true when
	// the previous token was such a word. prevColonPlain is true when the
	// previous token was a plain tag separator. afterIn is true right after
	// an IN. lists has one entry per open "(": true when that "(" or any
	// enclosing one opened an IN list or the arguments of a value, false when
	// every open "(" is a group.
	keyPos, keyCand, prevColonPlain, afterIn bool
	lists                                    []bool
	// inLists is parallel to lists: true when that "(" or any enclosing one
	// opened the list of an IN, whose items are values, never operators.
	inLists []bool
}

// inList reports whether the lexer is inside the parentheses of an IN list.
func (l *colonWordLexer) inList() bool {
	return len(l.lists) > 0 && l.lists[len(l.lists)-1]
}

// inInList reports whether the lexer is inside the parentheses of an IN list,
// as in "k IN (a, b)", but not of a value list such as "k:(a OR b)".
func (l *colonWordLexer) inInList() bool {
	return len(l.inLists) > 0 && l.inLists[len(l.inLists)-1]
}

var operatorWords = map[string]bool{"AND": true, "OR": true, "and": true, "or": true}

// track updates the tag-separator state for tok. touchesColon is true when
// tok directly follows a colon, which makes a word part of a value.
func (l *colonWordLexer) track(tok lexer.Token, touchesColon bool) {
	wasKey, wasIn := l.keyCand, l.afterIn
	keyPosBefore := l.keyPos
	l.keyCand, l.afterIn, l.prevColonPlain = false, false, false

	isWord := tok.Type == l.ident && !touchesColon
	switch {
	case tok.Type == l.punct && tok.Value == "{":
		l.keyPos, l.lists, l.inLists = true, nil, nil
	case tok.Type == l.closeTok && tok.Value == "}":
		l.keyPos, l.lists, l.inLists = false, nil, nil
	case tok.Type == l.punct && tok.Value == "(":
		// A "(" after an IN or after a value opens a list, as in "k:IN (a:x)",
		// not a group.
		l.inLists = append(l.inLists, l.inInList() || wasIn)
		l.lists = append(l.lists, l.inList() || wasIn || !l.keyPos)
		l.keyPos = !l.inList()
	case tok.Type == l.closeTok && tok.Value == ")":
		if len(l.lists) > 0 {
			l.lists = l.lists[:len(l.lists)-1]
			l.inLists = l.inLists[:len(l.inLists)-1]
		}
		l.keyPos = false
	case tok.Type == l.punct && tok.Value == ",":
		l.keyPos = !l.inList()
	case tok.Type == l.punct && tok.Value == "!":
		// A "!" keeps the position of the key it negates.
	case tok.Type == l.punct && tok.Value == ":":
		l.keyPos = false
		l.prevColonPlain = wasKey
	case l.isMixed(tok) && l.mixedOp(tok) == "IN":
		l.keyCand, l.keyPos, l.afterIn = keyPosBefore, false, true
	case l.isMixed(tok) && l.mixedOp(tok) == "NOT":
		l.keyCand = keyPosBefore
	case l.isMixed(tok):
		// An AND or OR. It is an operator or a key, and either way a tag
		// may follow.
		l.keyCand = keyPosBefore
		l.keyPos = !l.inList()
	case isWord && operatorWords[tok.Value]:
		l.keyPos = !l.inList()
	case isWord && (tok.Value == "NOT" || tok.Value == "not"):
		// "NOT x:y" negates a tag, and "k NOT IN" follows a key. Either way
		// the position is unchanged.
	case isWord && (tok.Value == "IN" || tok.Value == "in"):
		l.keyPos, l.afterIn = false, true
	case tok.Type == l.ident || tok.Type == l.filterID:
		l.keyCand = l.keyPos
		l.keyPos = false
	default:
		l.keyPos = false
	}
}

// read returns the next token, taking a token that was read ahead first.
func (l *colonWordLexer) read() (lexer.Token, error) {
	if len(l.pending) > 0 {
		tok := l.pending[0]
		l.pending = l.pending[1:]
		return tok, nil
	}
	return l.inner.Next()
}

// unread puts tok back, so the next read returns it before the pending ones.
func (l *colonWordLexer) unread(tok lexer.Token) {
	l.pending = append([]lexer.Token{tok}, l.pending...)
}

// joinsDot reports whether next continues a value that starts with a dot, as
// in ".x" or ".*": next must touch the dot and be a word or a wildcard.
func (l *colonWordLexer) joinsDot(dot, next lexer.Token) bool {
	if next.Pos.Offset != dot.Pos.Offset+1 {
		return false
	}
	return next.Type == l.ident || next.Type == l.filterID || next.Type == l.punct && next.Value == "*"
}

// splitNumber cuts a number off the front of a word that glues it to an
// operator, as in the "1000*1000" of "(a{*})*1000*1000": an Ident may contain
// "*", "/" and "-", so the lexer reads the whole run as one word. The number is
// returned, and the operator and the rest go back to be read again. Any other
// word, metric name or literal argument is returned as it is.
func (l *colonWordLexer) splitNumber(tok lexer.Token) lexer.Token {
	end := 0
	for end < len(tok.Value) && (tok.Value[end] >= '0' && tok.Value[end] <= '9') {
		end++
	}
	if end > 0 && end+1 < len(tok.Value) && tok.Value[end] == '.' {
		frac := end + 1
		for frac < len(tok.Value) && tok.Value[frac] >= '0' && tok.Value[frac] <= '9' {
			frac++
		}
		if frac > end+1 {
			end = frac
		}
	}
	if end == 0 || end >= len(tok.Value) || !strings.ContainsRune("*/-", rune(tok.Value[end])) {
		return tok
	}
	if l.keepsNumberWord(tok) {
		return tok
	}
	at := func(i int) lexer.Position {
		pos := tok.Pos
		pos.Offset += i
		pos.Column += i
		return pos
	}
	if end+1 < len(tok.Value) {
		l.unread(lexer.Token{Type: l.ident, Value: tok.Value[end+1:], Pos: at(end + 1)})
	}
	l.unread(lexer.Token{Type: l.punct, Value: tok.Value[end : end+1], Pos: at(end)})
	tok.Value = tok.Value[:end]
	return tok
}

// splitDash turns a tag key written with a leading dash, as in "-env:prod",
// into the "!" of a negated tag followed by the key. Any other token is
// returned as it is.
func (l *colonWordLexer) splitDash(tok lexer.Token) lexer.Token {
	rest := tok.Value[1:]
	if tok.Value[0] != '-' || rest == "" || !isWordStart(rest[0]) {
		return tok
	}
	key := tok
	key.Type, key.Value = l.ident, rest
	key.Pos.Offset++
	key.Pos.Column++
	l.unread(key)
	tok.Type, tok.Value = l.punct, "!"
	return tok
}

func isWordStart(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// A numeric prefix need not be arithmetic in a metric name or literal argument.
func (l *colonWordLexer) keepsNumberWord(tok lexer.Token) bool {
	if l.aggregatorColon() || l.wholeArg() {
		return true
	}
	if l.prev.Value == "=" && l.nextEndsArg() {
		return true
	}
	return l.slashPath(tok)
}

// slashPath reports whether a word with no aggregator is a metric name that
// starts with a number and a slash, as in "2/path{*}": it is followed by the
// "{" of a filter. A "*" is left to be read as multiplication, as in
// "2*b{*}", which is "2 * b{*}" even though "sum:2*b{*}" names a metric.
func (l *colonWordLexer) slashPath(tok lexer.Token) bool {
	if strings.Contains(tok.Value, "*") {
		return false
	}
	ahead := l.peek(1)
	return len(ahead) == 1 && ahead[0].Type == l.punct && ahead[0].Value == "{"
}

// nextEndsArg reports whether the token after the one being read is a "," or
// ")", which ends an argument.
func (l *colonWordLexer) nextEndsArg() bool {
	ahead := l.peek(1)
	return len(ahead) == 1 && (ahead[0].Value == "," || ahead[0].Value == ")")
}

// wholeArg reports whether the word about to be read is a whole positional
// argument, as in the "-1" of "clamp_min(x, -1)" and ".timeshift(-900)".
func (l *colonWordLexer) wholeArg() bool {
	return (l.prev.Value == "," || l.afterMethodOpen()) && l.nextEndsArg()
}

// afterMethodOpen reports whether the previous token is the "(" that opens the
// arguments of a method, as in ".timeshift(", whose arguments are literals. The
// first argument of a function, as in "abs(", is an expression.
func (l *colonWordLexer) afterMethodOpen() bool {
	return l.started && l.prev.Type == l.punct && l.prev.Value == "(" && l.prev2.Type == l.ident &&
		l.prev3.Type == l.punct && l.prev3.Value == "."
}

// aggregatorColon reports whether the previous token is the colon that follows
// an aggregator, as in "sum:" or "sum: ". The word after it is a metric name,
// such as the "2/path" of "sum:2/path{*}", and is never split into arithmetic.
func (l *colonWordLexer) aggregatorColon() bool {
	return l.started && l.prev.Type == l.punct && l.prev.Value == ":" &&
		l.prev2.Type == l.ident && l.prev2.Value != ""
}

// Parentheses drive recursive descent in filters, expressions and calls.
const maxParenDepth = 128

func (l *colonWordLexer) Next() (lexer.Token, error) {
	tok, err := l.next()
	if err != nil {
		return tok, err
	}
	switch tok.Value {
	case "(":
		l.openParens++
		if l.openParens > maxParenDepth {
			return tok, &lexer.Error{Pos: tok.Pos, Msg: "parentheses nested too deeply"}
		}
	case ")":
		l.openParens = max(0, l.openParens-1)
	}
	l.prev3, l.prev2 = l.prev2, l.prev
	l.prev, l.started = tok, true
	return tok, nil
}

// splitSign cuts the sign off a number or word that starts with one when the
// sign is an operator, as in the "-1" of "-1 * x", the "-diff" of "-diff(x)",
// the "-b" of "fn(a{*}, -b{*})" and the "+2" of "(1+2)". A sign after an
// operand is a binary operator. A minus is also a unary operator at the start
// of the query, after "(", a comma, an operator or a colon; there is no unary
// plus, so "+1" elsewhere is a number. After anything else, such as the ">" of
// a monitor, the word is left as it is, and so is a whole literal argument:
// "-1" in "clamp_min(x, -1)" and in ".timeshift(-900)" is a value.
func (l *colonWordLexer) splitSign(tok lexer.Token) lexer.Token {
	signedWord := len(tok.Value) > 1 && strings.ContainsAny(tok.Value[:1], "+-") && isWordStart(tok.Value[1])
	if !signedWord || !l.signIsOperator(tok) || l.wholeArg() {
		return tok
	}
	word := tok
	word.Type, word.Value = l.ident, tok.Value[1:]
	word.Pos.Offset++
	word.Pos.Column++
	l.unread(word)
	tok.Type, tok.Value = l.punct, tok.Value[:1]
	return tok
}

// signIsOperator reports whether a sign at this place is a unary or binary
// operator rather than part of a value.
func (l *colonWordLexer) signIsOperator(tok lexer.Token) bool {
	// Outside a filter, the punctuation token "*" is multiplication, not a wildcard operand.
	if !l.started {
		return tok.Value[0] == '-'
	}
	if l.prev.Type != l.punct && l.endsOperand(l.prev) {
		return true
	}
	if tok.Value[0] == '+' {
		return false
	}
	switch l.prev.Value {
	case "(", ",", "+", "-", "*", "/", ":":
		return true
	}
	return false
}

// splitTemplateKey makes a template variable that is a tag key, as in the
// "$cluster" of "{!$cluster:x}", a key word: the filter grammar takes a key as
// an Ident, and likewise a variable before IN or NOT IN. A variable with no
// colon right after it stays a FilterIdent, a bare tag.
func (l *colonWordLexer) splitTemplateKey(tok lexer.Token) lexer.Token {
	if len(tok.Value) < 2 || tok.Value[0] != '$' {
		return tok
	}
	ahead := l.peek(2)
	if len(ahead) == 0 {
		return tok
	}
	next := ahead[0]
	if (next.Type == l.punct && next.Value == ":" && next.Pos.Offset == tok.Pos.Offset+len(tok.Value)) || followsIn(ahead) {
		tok.Type = l.ident
	}
	return tok
}

// operatorOf returns "AND", "OR", "NOT" or "IN" when word is one of them in any
// mix of upper and lower case, and "" otherwise.
func operatorOf(word string) string {
	switch up := strings.ToUpper(word); up {
	case "AND", "OR", "NOT", "IN":
		return up
	}
	return ""
}

// exactOperatorOf is operatorOf for the two spellings the grammar reads by
// itself, "AND" and "and". A word in any other mix of cases that the lexer left
// as it is was found to be a key, a value, a list item or a bare tag.
func exactOperatorOf(word string) string {
	if op := operatorOf(word); op != "" && (word == op || word == strings.ToLower(op)) {
		return op
	}
	return ""
}

// endsOperand reports whether tok ends an operand: a key, a value, a wildcard
// or a closed group. An "AND" or "or" does not, because the grammar reads it as
// an operator. A word in a mix of cases does when the lexer left it as it is,
// because it was not read as an operator.
func (l *colonWordLexer) endsOperand(tok lexer.Token) bool {
	switch tok.Type {
	case l.ident:
		return exactOperatorOf(tok.Value) == ""
	case l.filterID, l.colonWord, l.str, l.num:
		return true
	}
	if l.isMixed(tok) {
		return true
	}
	switch tok.Type {
	case l.closeTok:
		return tok.Value == ")"
	case l.punct:
		return tok.Value == "*"
	}
	return false
}

// peek returns the next n tokens without consuming them.
func (l *colonWordLexer) peek(n int) []lexer.Token {
	var toks []lexer.Token
	for len(toks) < n {
		tok, err := l.read()
		if err != nil {
			break
		}
		toks = append(toks, tok)
	}
	l.pending = append(append([]lexer.Token{}, toks...), l.pending...)
	return toks
}

// followsIn reports whether ahead starts with IN or NOT IN in any mix of cases.
// A template variable before them is a tag key, as in "{$v IN (x)}".
func followsIn(ahead []lexer.Token) bool {
	switch operatorOf(ahead[0].Value) {
	case "IN":
		return true
	case "NOT":
		return len(ahead) > 1 && operatorOf(ahead[1].Value) == "IN"
	}
	return false
}

// isMixed reports whether tok is an operator word in a mix of cases.
func (l *colonWordLexer) isMixed(tok lexer.Token) bool {
	return l.mixedOp(tok) != ""
}

// mixedOp returns the operator a token of a mixed-case type stands for.
func (l *colonWordLexer) mixedOp(tok lexer.Token) string {
	return l.mixedNames[tok.Type]
}

// mixedType returns the token type of word when it may be an operator in this
// place, and false otherwise. Only the place before the word is read here:
// whether the word is the operator or a key, a value or a bare tag is up to
// the grammar, which sees what follows it.
//
//   - AND and OR follow an operand.
//   - NOT follows an operand or a key, an AND or an OR, or starts a tag.
//   - IN follows a key, which only the grammar knows, so it is always marked.
func (l *colonWordLexer) mixedType(word string) (lexer.TokenType, bool) {
	op := operatorOf(word)
	if op == "" || word == op || word == strings.ToLower(op) {
		return 0, false
	}
	fits := true
	switch op {
	case "AND", "OR":
		fits = l.started && l.endsOperand(l.prev)
	case "NOT":
		prevOp := ""
		if l.started && l.prev.Type == l.ident {
			prevOp = exactOperatorOf(l.prev.Value)
		}
		start := l.started && l.prev.Type == l.punct && (l.prev.Value == "{" || l.prev.Value == "," || l.prev.Value == "(")
		fits = l.keyCand || l.started && l.endsOperand(l.prev) || prevOp == "AND" || prevOp == "OR" || start
	}
	return l.mixed[op], fits
}

func (l *colonWordLexer) next() (lexer.Token, error) {
	tok, err := l.read()
	if err != nil {
		return tok, err
	}
	touchesColon := l.prevColon && tok.Pos.Offset == l.prevColonEnd
	if tok.Type == l.ident && !touchesColon && l.depth > 0 && !l.inInList() {
		if typ, fits := l.mixedType(tok.Value); fits {
			tok.Type = typ
		}
	}
	if tok.Type == l.ident && !touchesColon && l.inInList() && (tok.Value == "IN" || tok.Value == "in") {
		// "in" in "c IN (au, in)" is a value, not the operator.
		tok.Type = l.colonWord
	}
	if tok.Type == l.ident && l.depth == 0 && !touchesColon {
		tok = l.splitNumber(tok)
	}
	if l.depth == 0 {
		// Only a FilterIdent or Float can start with a sign and go on with a word.
		tok = l.splitSign(tok)
	}
	if tok.Type == l.filterID && l.depth > 0 && l.keyPos && !touchesColon {
		tok = l.splitDash(tok)
		tok = l.splitTemplateKey(tok)
	}
	plainValue := touchesColon && l.prevColonPlain
	l.prevColon = false
	l.track(tok, touchesColon)

	switch {
	case tok.Type == l.punct && tok.Value == "{":
		l.depth++
	case tok.Type == l.closeTok && tok.Value == "}" && l.depth > 0:
		l.depth--
	case tok.Type == l.punct && tok.Value == ":":
		l.prevColon = true
		l.prevColonEnd = tok.Pos.Offset + 1
	case tok.Type == l.ident && touchesColon && l.depth > 0 && operatorOf(tok.Value) != "":
		tok.Type = l.colonWord
	case tok.Type == l.punct && plainValue && l.depth > 0 && (tok.Value == "-" || tok.Value == "/"):
		// A lone "-" or "/" after a tag separator, as in "code:-", is a whole
		// value.
		tok.Type = l.filterID
	case tok.Type == l.punct && plainValue && l.depth > 0 && tok.Value == ".":
		// A value that starts with a dot, as in ".x" or ".*", is one token.
		next, err := l.read()
		if err != nil {
			return tok, err
		}
		if l.joinsDot(tok, next) {
			tok.Type = l.filterID
			tok.Value += next.Value
		} else {
			l.unread(next)
		}
	}

	return tok, nil
}
