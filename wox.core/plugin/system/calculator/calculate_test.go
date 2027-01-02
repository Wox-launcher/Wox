package calculator

import "testing"

func TestCalculateCaseInsensitiveFunctions(t *testing.T) {
	tests := []struct {
		expression string
		expected   string
	}{
		{expression: "SQRT(9)", expected: "3"},
		{expression: "Abs(-5)", expected: "5"},
		{expression: "MAX(2, 10)", expected: "10"},
		{expression: "Pow(2, 10)", expected: "1024"},
		{expression: "ROUND(2.5)", expected: "3"},
		{expression: "Sin(0)", expected: "0"},
		{expression: "SQRT(9) + PI - pi", expected: "3"},
	}

	for _, tc := range tests {
		result, err := Calculate(tc.expression, ",", ".")
		if err != nil {
			t.Errorf("Calculate(%q) returned an error: %v", tc.expression, err)
			continue
		}
		if result.String() != tc.expected {
			t.Errorf("Calculate(%q) = %s, expected %s", tc.expression, result, tc.expected)
		}
	}

	if result, err := Calculate("FOO(9)", ",", "."); err == nil {
		t.Errorf("Calculate(\"FOO(9)\") unexpectedly succeeded with %s", result)
	}
}
