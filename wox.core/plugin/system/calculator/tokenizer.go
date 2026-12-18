package calculator

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	"wox/util/calc"

	"github.com/shopspring/decimal"
)

type tokenKind string

const (
	reservedToken tokenKind = "reserved"
	numberToken   tokenKind = "number"
	identToken    tokenKind = "ident"
	eosToken      tokenKind = "eos"
)

type token struct {
	kind tokenKind
	val  decimal.Decimal
	str  string
}

type invalidTokenError struct {
	input    string
	position int
}

func (e *invalidTokenError) Error() string {
	curr := ""
	pos := e.position
	for _, line := range strings.Split(e.input, "\n") {
		lineLen := utf8.RuneCountInString(line)
		curr += line + "\n"
		if pos < lineLen {
			if pos < 0 {
				return ""
			}
			return curr + strings.Repeat(" ", pos) + "^ invalid token"
		}
		pos -= lineLen + 1
	}
	return ""
}

const (
	operators             = "+-*/^(),;"
	maxScientificExponent = 1000
)

func isOperator(char rune) bool {
	for _, op := range operators {
		if char == op {
			return true
		}
	}
	return false
}

func isAlpha(char rune) bool {
	return (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z')
}

func isAlNum(char rune) bool {
	return isAlpha(char) || (char >= '0' && char <= '9')
}

// scanScientificExponent parses an optional e/E scientific exponent immediately following a number.
func scanScientificExponent(chars []rune, start int) (exp int, end int, matched bool, err error) {
	if start >= len(chars) || (chars[start] != 'e' && chars[start] != 'E') {
		return 0, start, false, nil
	}

	j := start + 1
	if j < len(chars) && (chars[j] == '+' || chars[j] == '-') {
		j++
	}

	digitStart := j
	for j < len(chars) && chars[j] >= '0' && chars[j] <= '9' {
		j++
	}
	if j == digitStart {
		return 0, start, false, nil
	}

	expStr := string(chars[start+1 : j])
	exp, convErr := strconv.Atoi(expStr)
	if convErr != nil || exp < -maxScientificExponent || exp > maxScientificExponent {
		return 0, start, true, fmt.Errorf("scientific notation exponent out of range: %s", expStr)
	}

	return exp, j, true, nil
}

func tokenize(input string, thousandsSep, decimalSep string) ([]token, error) {
	input = calc.NormalizeNumberSeparators(input)
	chars := []rune(input)
	i := 0
	n := len(chars)
	tokens := []token{}
	for i < n {
		char := chars[i]
		if unicode.IsSpace(char) {
			i++
			continue
		}

		if isAlpha(char) {
			start := i
			i++
			for i < n && isAlNum(chars[i]) {
				i++
			}
			tokens = append(tokens,
				token{kind: identToken, str: string(chars[start:i])})
			continue
		}

		if number, err := calc.NumberPrefix(chars, &i, n, thousandsSep, decimalSep); err == nil {
			val, parseErr := decimal.NewFromString(number)
			if parseErr != nil {
				return nil, parseErr
			}
			exp, end, matched, expErr := scanScientificExponent(chars, i)
			if expErr != nil {
				return nil, expErr
			}
			if matched {
				val = val.Shift(int32(exp))
				i = end
			}
			tokens = append(tokens, token{kind: numberToken, val: val})
			continue
		}

		if isOperator(char) {
			tokens = append(tokens, token{kind: reservedToken, str: string(char)})
			i++
			continue
		}

		return nil, &invalidTokenError{input: input, position: i}
	}
	tokens = append(tokens, token{kind: eosToken})
	return tokens, nil
}
