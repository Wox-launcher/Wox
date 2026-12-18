package calculator

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
)

func TestTokenize(t *testing.T) {
	tests := []struct {
		input        string
		thousandsSep string
		decimalSep   string
		expected     []token
		hasError     bool
	}{
		{
			input:        "0.01",
			thousandsSep: "",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.NewFromFloat(0.01)},
				{kind: eosToken},
			},
			hasError: false,
		},
		{
			input:        ".01",
			thousandsSep: "",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.NewFromFloat(0.01)},
				{kind: eosToken},
			},
			hasError: false,
		},
		{
			input:        "1 + .5",
			thousandsSep: "",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.NewFromFloat(1)},
				{kind: reservedToken, str: "+"},
				{kind: numberToken, val: decimal.NewFromFloat(0.5)},
				{kind: eosToken},
			},
			hasError: false,
		},
		// Test US/Standard format (Comma thousands, Dot decimal)
		{
			input:        "1,234.56",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.NewFromFloat(1234.56)},
				{kind: eosToken},
			},
			hasError: false,
		},
		// Test European format (Dot thousands, Comma decimal)
		{
			input:        "1.234,56",
			thousandsSep: ".",
			decimalSep:   ",",
			expected: []token{
				{kind: numberToken, val: decimal.NewFromFloat(1234.56)},
				{kind: eosToken},
			},
			hasError: false,
		},
		// Test SI format (Space thousands, Comma decimal)
		{
			input:        "1 234,56",
			thousandsSep: " ",
			decimalSep:   ",",
			expected: []token{
				{kind: numberToken, val: decimal.NewFromFloat(1234.56)},
				{kind: eosToken},
			},
			hasError: false,
		},
		// Test SI format with narrow no-break space
		{
			input:        "1\u202F234,56",
			thousandsSep: " ",
			decimalSep:   ",",
			expected: []token{
				{kind: numberToken, val: decimal.NewFromFloat(1234.56)},
				{kind: eosToken},
			},
			hasError: false,
		},
		// Test Swiss format (Apostrophe thousands, Dot decimal)
		{
			input:        "1'234.56",
			thousandsSep: "'",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.NewFromFloat(1234.56)},
				{kind: eosToken},
			},
			hasError: false,
		},
		// Test Argument Separation Conflict: max(1,2) with Comma Decimal
		// Should parse as one number 1.2
		{
			input:        "max(1,2)",
			thousandsSep: ".",
			decimalSep:   ",",
			expected: []token{
				{kind: identToken, str: "max"},
				{kind: reservedToken, str: "("},
				{kind: numberToken, val: decimal.NewFromFloat(1.2)},
				{kind: reservedToken, str: ")"},
				{kind: eosToken},
			},
			hasError: false,
		},
		// Test Argument Separation with Semicolon: max(1;2) with Comma Decimal
		{
			input:        "max(1;2)",
			thousandsSep: ".",
			decimalSep:   ",",
			expected: []token{
				{kind: identToken, str: "max"},
				{kind: reservedToken, str: "("},
				{kind: numberToken, val: decimal.NewFromFloat(1)},
				{kind: reservedToken, str: ";"},
				{kind: numberToken, val: decimal.NewFromFloat(2)},
				{kind: reservedToken, str: ")"},
				{kind: eosToken},
			},
			hasError: false,
		},
		{
			input:        "1_000_000 * 2",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.NewFromInt(1000000)},
				{kind: reservedToken, str: "*"},
				{kind: numberToken, val: decimal.NewFromInt(2)},
				{kind: eosToken},
			},
			hasError: false,
		},
		{
			input:        "3.141_592",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("3.141592")},
				{kind: eosToken},
			},
			hasError: false,
		},
		{
			input:        "1__000",
			thousandsSep: ",",
			decimalSep:   ".",
			hasError:     true,
		},
		{
			input:        "1_000_",
			thousandsSep: ",",
			decimalSep:   ".",
			hasError:     true,
		},
		// Test Argument Separation Conflict: max(1, 2) with Comma Decimal (Space separates)
		// Should parse as 1, separator, 2. But wait, token logic consumes comma as decimal if followed by digit.
		// Space breaks the "followed by digit" check? No, space is after comma.
		// If input is "1, 2". "1" is parsed. "," is checked. Is next char digit? No, space.
		// So "," is NOT consumed as decimal. It becomes reservedToken.
		{
			input:        "max(1, 2)",
			thousandsSep: ".",
			decimalSep:   ",",
			expected: []token{
				{kind: identToken, str: "max"},
				{kind: reservedToken, str: "("},
				{kind: numberToken, val: decimal.NewFromFloat(1)},
				{kind: reservedToken, str: ","},
				{kind: numberToken, val: decimal.NewFromFloat(2)},
				{kind: reservedToken, str: ")"},
				{kind: eosToken},
			},
			hasError: false,
		},
		// Scientific notation
		{
			input:        "2.7e4",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("27000")},
				{kind: eosToken},
			},
		},
		{
			input:        "2.3E-2",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("0.023")},
				{kind: eosToken},
			},
		},
		{
			input:        "1e+5",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("100000")},
				{kind: eosToken},
			},
		},
		{
			input:        ".5e3",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("500")},
				{kind: eosToken},
			},
		},
		{
			input:        "5.e3",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("5000")},
				{kind: eosToken},
			},
		},
		{
			input:        "1e0",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("1")},
				{kind: eosToken},
			},
		},
		{
			input:        "1e-0",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("1")},
				{kind: eosToken},
			},
		},
		{
			input:        "1e04",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("10000")},
				{kind: eosToken},
			},
		},
		{
			input:        "1,000.5e2",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("100050")},
				{kind: eosToken},
			},
		},
		{
			input:        "1.000,5e2",
			thousandsSep: ".",
			decimalSep:   ",",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("100050")},
				{kind: eosToken},
			},
		},
		{
			input:        "1_000e3",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("1000000")},
				{kind: eosToken},
			},
		},
		{
			input:        "2.7e4 / 15",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("27000")},
				{kind: reservedToken, str: "/"},
				{kind: numberToken, val: decimal.RequireFromString("15")},
				{kind: eosToken},
			},
		},
		{
			input:        "1e3 + e",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("1000")},
				{kind: reservedToken, str: "+"},
				{kind: identToken, str: "e"},
				{kind: eosToken},
			},
		},
		{
			input:        "max(5,e)",
			thousandsSep: ".",
			decimalSep:   ",",
			expected: []token{
				{kind: identToken, str: "max"},
				{kind: reservedToken, str: "("},
				{kind: numberToken, val: decimal.RequireFromString("5")},
				{kind: reservedToken, str: ","},
				{kind: identToken, str: "e"},
				{kind: reservedToken, str: ")"},
				{kind: eosToken},
			},
		},
		// A separator followed by more than 3 digits is not a thousands
		// separator, so the comma separates the arguments here.
		{
			input:        "pow(2,1000)",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: identToken, str: "pow"},
				{kind: reservedToken, str: "("},
				{kind: numberToken, val: decimal.RequireFromString("2")},
				{kind: reservedToken, str: ","},
				{kind: numberToken, val: decimal.RequireFromString("1000")},
				{kind: reservedToken, str: ")"},
				{kind: eosToken},
			},
		},
		{
			input:        "1e",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("1")},
				{kind: identToken, str: "e"},
				{kind: eosToken},
			},
		},
		{
			input:        "1e+",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("1")},
				{kind: identToken, str: "e"},
				{kind: reservedToken, str: "+"},
				{kind: eosToken},
			},
		},
		{
			input:        "1e 4",
			thousandsSep: ",",
			decimalSep:   ".",
			expected: []token{
				{kind: numberToken, val: decimal.RequireFromString("1")},
				{kind: identToken, str: "e"},
				{kind: numberToken, val: decimal.RequireFromString("4")},
				{kind: eosToken},
			},
		},
		{
			input:        "1e1001",
			thousandsSep: ",",
			decimalSep:   ".",
			hasError:     true,
		},
		{
			input:        "1e-1001",
			thousandsSep: ",",
			decimalSep:   ".",
			hasError:     true,
		},
		{
			input:        "1e99999999999999999999",
			thousandsSep: ",",
			decimalSep:   ".",
			hasError:     true,
		},
	}

	for _, test := range tests {
		tokens, err := tokenize(test.input, test.thousandsSep, test.decimalSep)
		if test.hasError {
			assert.Error(t, err, "Input: %s", test.input)
		} else {
			assert.NoError(t, err, "Input: %s", test.input)
			if err == nil {
				assert.Equal(t, len(test.expected), len(tokens), "Input: %s - Token count mismatch", test.input)
				for i, expectedToken := range test.expected {
					if i >= len(tokens) {
						break
					}
					actualToken := tokens[i]
					assert.Equal(t, expectedToken.kind, actualToken.kind, "Input: %s - Token %d kind mismatch", test.input, i)
					assert.Equal(t, expectedToken.str, actualToken.str, "Input: %s - Token %d str mismatch", test.input, i)
					if expectedToken.kind == numberToken {
						assert.True(t, expectedToken.val.Equal(actualToken.val), "Input: %s - Token %d val mismatch. Expected %s, got %s", test.input, i, expectedToken.val, actualToken.val)
					}
				}
			}
		}
	}
}

func TestInvalidTokenErrorMultilineMultibyte(t *testing.T) {
	_, err := tokenize("1+\u3000\n1$", ",", ".")
	if err == nil {
		t.Fatal("expected invalid token error")
	}
	want := "1+\u3000\n1$\n ^ invalid token"
	if got := err.Error(); got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
}
