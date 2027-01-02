package calc

import "testing"

func TestNumberPrefixDigitSeparator(t *testing.T) {
	tests := []struct {
		input        string
		thousandsSep string
		decimalSep   string
		want         string
		consumed     int
		wantErr      bool
	}{
		{input: "1_000_000", thousandsSep: ",", decimalSep: ".", want: "1000000", consumed: len("1_000_000")},
		{input: "1_000_000.25", thousandsSep: ",", decimalSep: ".", want: "1000000.25", consumed: len("1_000_000.25")},
		{input: "3.141_592", thousandsSep: ",", decimalSep: ".", want: "3.141592", consumed: len("3.141_592")},
		{input: "1_000,25", thousandsSep: ".", decimalSep: ",", want: "1000.25", consumed: len("1_000,25")},
		{input: "1_234,567.89", thousandsSep: ",", decimalSep: ".", want: "1234567.89", consumed: len("1_234,567.89")},
		{input: "10_0", thousandsSep: "", decimalSep: ".", want: "100", consumed: 4},
		{input: "1__000", thousandsSep: ",", decimalSep: ".", want: "1", consumed: 1},
		{input: "1_000_", thousandsSep: ",", decimalSep: ".", want: "1000", consumed: len("1_000")},
		{input: "1_.5", thousandsSep: ",", decimalSep: ".", want: "1", consumed: 1},
		{input: "1._5", thousandsSep: ",", decimalSep: ".", want: "1.", consumed: 2},
		{input: "_1000", thousandsSep: ",", decimalSep: ".", wantErr: true},
		{input: "1,234,567", thousandsSep: ",", decimalSep: ".", want: "1234567", consumed: len("1,234,567")},
		{input: "2,1000", thousandsSep: ",", decimalSep: ".", want: "2", consumed: 1},
		{input: "1,234,5678", thousandsSep: ",", decimalSep: ".", want: "1234", consumed: len("1,234")},
		{input: "1.2345", thousandsSep: ".", decimalSep: ",", want: "1", consumed: 1},
		{input: "1 2345", thousandsSep: " ", decimalSep: ".", want: "1", consumed: 1},
	}

	for _, test := range tests {
		chars := []rune(test.input)
		i := 0
		got, err := NumberPrefix(chars, &i, len(chars), test.thousandsSep, test.decimalSep)
		if test.wantErr {
			if err == nil {
				t.Errorf("NumberPrefix(%q) succeeded with %q", test.input, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("NumberPrefix(%q) returned an error: %v", test.input, err)
			continue
		}
		if got != test.want || i != test.consumed {
			t.Errorf("NumberPrefix(%q) = %q consumed %d, want %q consumed %d", test.input, got, i, test.want, test.consumed)
		}
	}
}

func TestNumberPrefixMultibyteSeparators(t *testing.T) {
	tests := []struct {
		input        string
		thousandsSep string
		decimalSep   string
		want         string
		consumed     int
	}{
		{input: "1\u00A0000", thousandsSep: "\u00A0", decimalSep: ",", want: "1000", consumed: len([]rune("1\u00A0000"))},
		{input: "1\u00A0234\u00A0567,89", thousandsSep: "\u00A0", decimalSep: ",", want: "1234567.89", consumed: len([]rune("1\u00A0234\u00A0567,89"))},
		{input: "1\u00A02345", thousandsSep: "\u00A0", decimalSep: ",", want: "1", consumed: 1},
		{input: "1\u202F000", thousandsSep: "\u202F", decimalSep: ",", want: "1000", consumed: len([]rune("1\u202F000"))},
		{input: "1\u202F99000", thousandsSep: "\u202F", decimalSep: ",", want: "1", consumed: 1},
		{input: "1\u2019234.5", thousandsSep: "\u2019", decimalSep: ".", want: "1234.5", consumed: len([]rune("1\u2019234.5"))},
		{input: "1\u066B5", thousandsSep: "\u066C", decimalSep: "\u066B", want: "1.5", consumed: len([]rune("1\u066B5"))},
		{input: "1\u066C234\u066B56", thousandsSep: "\u066C", decimalSep: "\u066B", want: "1234.56", consumed: len([]rune("1\u066C234\u066B56"))},
	}

	for _, test := range tests {
		chars := []rune(test.input)
		i := 0
		got, err := NumberPrefix(chars, &i, len(chars), test.thousandsSep, test.decimalSep)
		if err != nil {
			t.Errorf("NumberPrefix(%q) returned an error: %v", test.input, err)
			continue
		}
		if got != test.want || i != test.consumed {
			t.Errorf("NumberPrefix(%q) = %q consumed %d, want %q consumed %d", test.input, got, i, test.want, test.consumed)
		}
	}
}
