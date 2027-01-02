package calc

import (
	"errors"
	"slices"
	"strings"
)

func isOperator(r rune) bool { return strings.ContainsRune("+-*/^(),;", r) }

// numberPrefix parses a number string with given separators.
func NumberPrefix(chars []rune, i *int, n int, thousandsSep, decimalSep string) (string, error) {
	current := *i
	seenDecimal := false
	var sb strings.Builder
	decimalRunes := []rune(decimalSep)
	thousandsRunes := []rune(thousandsSep)

	for current < n {
		char := chars[current]

		// 1. Check for Digit
		if char >= '0' && char <= '9' {
			sb.WriteRune(char)
			current++
			continue
		}

		// 2. Check for Decimal Separator
		if !seenDecimal && len(decimalRunes) > 0 && current+len(decimalRunes) <= n && slices.Equal(chars[current:current+len(decimalRunes)], decimalRunes) {
			// If decimalSep is also an operator (like ','), only consume it if valid as decimal part
			// Heuristic: require following digit if it's an ambiguous separator
			shouldConsume := true
			isAmbiguous := isOperator(decimalRunes[0])
			sepLen := len(decimalRunes)

			if isAmbiguous {
				if current+sepLen < n {
					nextChar := chars[current+sepLen]
					// Check if next char is digit
					if nextChar < '0' || nextChar > '9' {
						shouldConsume = false
					}
				} else {
					// EOF after separator? "1,". Treat as valid.
				}
			}

			if shouldConsume {
				current += sepLen
				sb.WriteRune('.')
				seenDecimal = true
				continue
			}
		}

		// 3. Check for Thousands Separator
		// Only allowed before decimal point
		if !seenDecimal && len(thousandsRunes) > 0 && current+len(thousandsRunes) <= n && slices.Equal(chars[current:current+len(thousandsRunes)], thousandsRunes) {
			sepLen := len(thousandsRunes)
			// Must be followed by exactly 3 digits. A fourth digit means the
			// separator is not grouping this number, e.g. the comma in pow(2,1000).
			if current+sepLen+3 <= n {
				validGroup := true
				for k := 0; k < 3; k++ {
					if chars[current+sepLen+k] < '0' || chars[current+sepLen+k] > '9' {
						validGroup = false
						break
					}
				}
				if validGroup && current+sepLen+3 < n {
					next := chars[current+sepLen+3]
					if next >= '0' && next <= '9' {
						validGroup = false
					}
				}
				if validGroup {
					current += sepLen // consume separator
					// Don't consume it (skip it)
					continue
				}
			}
		}

		// Digit separator. An underscore between two digits is ignored
		// (1_000_000, 3.141_592). It is independent of the thousands-separator
		// setting and does not require groups of three. A leading, trailing,
		// doubled, or decimal-adjacent underscore stays unconsumed so the
		// expression is rejected instead of silently changing value.
		if char == '_' && current+1 < n && current > *i {
			prev := chars[current-1]
			next := chars[current+1]
			if prev >= '0' && prev <= '9' && next >= '0' && next <= '9' {
				current++
				continue
			}
		}

		// Nothing matched, break
		break
	}

	if sb.Len() == 0 || (sb.Len() == 1 && sb.String() == ".") {
		return "", errors.New("expected a number")
	}

	*i = current
	return sb.String(), nil
}

// NormalizeNumberSeparators makes equivalent Unicode grouping spaces consistent.
func NormalizeNumberSeparators(input string) string {
	replacer := strings.NewReplacer(
		"\u00A0", " ", // no-break space
		"\u202F", " ", // narrow no-break space
		"\u2009", " ", // thin space
		"\u2007", " ", // figure space
	)
	return replacer.Replace(input)
}
