package calculator

import (
	"context"
	"sync"
	"testing"
	"time"
	"wox/common"
	"wox/plugin"
)

type calculatorTestAPI struct {
	plugin.API

	mu       sync.Mutex
	settings map[string]string
}

func (a *calculatorTestAPI) GetSetting(ctx context.Context, key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings[key]
}

func (a *calculatorTestAPI) SaveSetting(ctx context.Context, key string, value string, isPlatformSpecific bool) {
	a.mu.Lock()
	a.settings[key] = value
	a.mu.Unlock()
}

func (a *calculatorTestAPI) Log(ctx context.Context, level plugin.LogLevel, msg string) {}

// TestCalculateExactRationalArithmetic verifies that intermediate division is not rounded.
func TestCalculateExactRationalArithmetic(t *testing.T) {
	tests := []struct {
		expression string
		expected   string
	}{
		{expression: "2/3*6", expected: "4"},
		{expression: "1/3*3", expected: "1"},
		{expression: "1/3", expected: "0.3333333333333333"},
	}

	for _, test := range tests {
		result, err := Calculate(test.expression, ",", ".")
		if err != nil {
			t.Fatalf("Calculate(%q) returned an error: %v", test.expression, err)
		}
		if result.String() != test.expected {
			t.Errorf("Calculate(%q) = %s, expected %s", test.expression, result, test.expected)
		}
	}
}

// TestCalculatePower verifies that integer powers keep every digit and other powers stay approximate.
func TestCalculatePower(t *testing.T) {
	tests := []struct {
		expression string
		expected   string
	}{
		{expression: "2^10", expected: "1024"},
		{expression: "2^64", expected: "18446744073709551616"},
		{expression: "3^40", expected: "12157665459056928801"},
		{expression: "(-3)^41", expected: "-36472996377170786403"},
		{expression: "pow(3,40)", expected: "12157665459056928801"},
		{expression: "2^100 - 2^100 + 1", expected: "1"},
		{expression: "2^100 / 2^99", expected: "2"},
		{expression: "1.1^2", expected: "1.21"},
		{expression: "(2/3)^2 * 9", expected: "4"},
		{expression: "-2^2", expected: "-4"},
		{expression: "(-2)^2", expected: "4"},
		{expression: "2^-2^2", expected: "0.0625"},
		{expression: "2^-2", expected: "0.25"},
		{expression: "(-2)^-3", expected: "-0.125"},
		{expression: "0^0", expected: "1"},
		{expression: "0^5", expected: "0"},
		{expression: "2^0.5", expected: "1.4142135623730951"},
		{expression: "4^-0.5", expected: "0.5"},
		{expression: "1.05^10", expected: "1.6288946267774414"},
		{expression: "2^1023 / 2^1022", expected: "2"},
		// Rounded bases do not expose their rounding error.
		{expression: "sqrt(17)^2", expected: "17"},
		{expression: "pow(sqrt(17),2)", expected: "17"},
		{expression: "sqrt(1000000000001)^2", expected: "1000000000001"},
		{expression: "pow(sqrt(1000000000001),2)", expected: "1000000000001"},
		{expression: "(sqrt(1000000000001) + 0)^2", expected: "1000000000001"},
		{expression: "abs(sqrt(1000000000001))^2", expected: "1000000000001"},
		{expression: "pi^2", expected: "9.869604401089358"},
		// Exact intermediate values stay exact whatever their size.
		{expression: "((2/3)^32)^2 * 3^64", expected: "18446744073709551616"},
		{expression: "pow(pow(2/3,32),2) * 3^64", expected: "18446744073709551616"},
		{expression: "(2/3)^64 * 3^64", expected: "18446744073709551616"},
		{expression: "abs(-3)^40", expected: "12157665459056928801"},
		{expression: "max(2,3)^40", expected: "12157665459056928801"},
		// The size limit applies to the actual result.
		{expression: "(4/3)^700 * (3/4)^700", expected: "1"},
		{expression: "(4/3)^-700 * (3/4)^-700", expected: "1"},
		// Powers of 0, 1 and -1 are exact for any integer exponent.
		{expression: "(-1)^9007199254740993", expected: "-1"},
		{expression: "pow(-1,9007199254740993)", expected: "-1"},
		{expression: "(-1)^9007199254740992", expected: "1"},
		{expression: "(-1)^-9007199254740993", expected: "-1"},
		{expression: "(3*1^2049)^40", expected: "12157665459056928801"},
		{expression: "(3+0^2049)^40", expected: "12157665459056928801"},
		// Functions that return one of their arguments keep its digits.
		{expression: "1.1^20 - abs(1.1^20)", expected: "0"},
		{expression: "3^40 - abs(3^40)", expected: "0"},
		{expression: "3^40 + abs(-(3^40))", expected: "24315330918113857602"},
		{expression: "3^40 - max(0,3^40)", expected: "0"},
		{expression: "3^40 - max(3^40,0)", expected: "0"},
		{expression: "3^40 - min(3^40,3^41)", expected: "0"},
		{expression: "3^40 - min(3^41,3^40)", expected: "0"},
		{expression: "3^40 - ceil(3^40)", expected: "0"},
		{expression: "3^40 - floor(3^40)", expected: "0"},
		{expression: "3^40 - round(3^40)", expected: "0"},
		{expression: "3^40 - roundtoeven(3^40)", expected: "0"},
		{expression: "3^40 - trunc(3^40)", expected: "0"},
		{expression: "round(2.5)^40", expected: "12157665459056928801"},
		// Only the selected argument decides whether the result is rounded.
		{expression: "max(3,sqrt(2))^40", expected: "12157665459056928801"},
		{expression: "min(sqrt(17),5)^2", expected: "17"},
		// Equal operands must preserve the exact value in either order.
		{expression: "max(3,sqrt(9))^40", expected: "12157665459056928801"},
		{expression: "max(sqrt(9),3)^40", expected: "12157665459056928801"},
		{expression: "min(3,sqrt(9))^40", expected: "12157665459056928801"},
		{expression: "min(sqrt(9),3)^40", expected: "12157665459056928801"},
		// Too many digits to expand exactly.
		{expression: "1.0000001^1000000", expected: "1.1051709126081526"},
		{expression: "(-1)^99999", expected: "-1"},
		{expression: "1^1e30", expected: "1"},
	}

	for _, test := range tests {
		result, err := Calculate(test.expression, ",", ".")
		if err != nil {
			t.Errorf("Calculate(%q) returned an error: %v", test.expression, err)
			continue
		}
		if result.String() != test.expected {
			t.Errorf("Calculate(%q) = %s, expected %s", test.expression, result, test.expected)
		}
	}

	for _, expression := range []string{"0^-1", "0^-2049", "pow(0,-1)", "2^1024", "9^9^9", "(-8)^(1/3)"} {
		if result, err := Calculate(expression, ",", "."); err == nil {
			t.Errorf("Calculate(%q) unexpectedly succeeded with %s", expression, result)
		}
	}
}

func TestCalculateDigitSeparator(t *testing.T) {
	result, err := Calculate("1_000_000 * 2", ",", ".")
	if err != nil {
		t.Fatalf("Calculate returned an error: %v", err)
	}
	if result.String() != "2000000" {
		t.Fatalf("Calculate = %s, expected 2000000", result)
	}

	api := &calculatorTestAPI{settings: map[string]string{
		"DecimalSeparator":   "Dot",
		"ThousandsSeparator": "Comma",
	}}
	calculator := &CalculatorPlugin{api: api, debounceInterval: time.Hour}
	response := calculator.Query(context.Background(), plugin.Query{
		Type:     plugin.QueryTypeInput,
		RawQuery: "1_000_000 * 2",
		Search:   "1_000_000 * 2",
	})
	if len(response.Results) != 1 || response.Results[0].Title != "2,000,000" {
		t.Fatalf("calculator query = %#v", response.Results)
	}
}

func TestCalculatorDisplayResultOptsIntoAutomaticQueryHistory(t *testing.T) {
	api := &calculatorTestAPI{settings: map[string]string{}}
	calculator := &CalculatorPlugin{api: api, debounceInterval: time.Hour}

	response := calculator.Query(context.Background(), plugin.Query{
		Type:     plugin.QueryTypeInput,
		RawQuery: "1+1",
		Search:   "1+1",
	})
	t.Cleanup(func() {
		if calculator.debounceTimer != nil {
			calculator.debounceTimer.Stop()
		}
	})

	if len(response.Results) != 1 {
		t.Fatalf("calculator query returned %d results", len(response.Results))
	}
	if p := response.Results[0].Payloads; len(p) != 1 || p[0].Type != plugin.ResultPayloadText || p[0].Text != "2" {
		t.Fatalf("text payload: %+v", p)
	}
	if !response.AutoRecordQueryHistory {
		t.Fatal("successful calculator query did not opt into automatic history")
	}
}

func TestCalculatorInvalidPromptDoesNotOptIntoAutomaticQueryHistory(t *testing.T) {
	api := &calculatorTestAPI{settings: map[string]string{}}
	calculator := &CalculatorPlugin{api: api, debounceInterval: time.Hour}

	response := calculator.Query(context.Background(), plugin.Query{
		Type:           plugin.QueryTypeInput,
		RawQuery:       "calculator invalid+",
		TriggerKeyword: "calculator",
		Search:         "invalid+",
	})

	empty := calculator.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "calculator"})
	if len(empty.Results) != 0 || empty.EmptyState == nil || empty.EmptyState.SubTitle != "i18n:plugin_calculator_expression_example" || empty.AutoRecordQueryHistory {
		t.Fatalf("empty calculator response = %+v", empty)
	}
	if len(response.Results) != 0 || response.EmptyState != nil {
		t.Fatalf("unmatched input = %+v", response)
	}
	if response.AutoRecordQueryHistory {
		t.Fatal("invalid calculator prompt opted into automatic history")
	}
}

func TestCalculatorStillRecordsPrivateHistoryAfterDebounce(t *testing.T) {
	api := &calculatorTestAPI{settings: map[string]string{}}
	calculator := &CalculatorPlugin{api: api, debounceInterval: 10 * time.Millisecond}

	response := calculator.Query(context.Background(), plugin.Query{
		Type:     plugin.QueryTypeInput,
		RawQuery: "2+2",
		Search:   "2+2",
	})
	if !response.AutoRecordQueryHistory {
		t.Fatal("successful calculator query did not opt into global automatic history")
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		api.mu.Lock()
		saved := api.settings["calculatorHistories"]
		api.mu.Unlock()
		if saved != "" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("calculator private history was not saved")
}

func TestCalculatorPrivateHistorySkipsConsecutiveDuplicate(t *testing.T) {
	api := &calculatorTestAPI{settings: map[string]string{}}
	calculator := &CalculatorPlugin{
		api:              api,
		debounceInterval: 10 * time.Millisecond,
		histories:        []CalculatorHistory{{Expression: "2+2", Result: "4"}},
	}

	calculator.Query(context.Background(), plugin.Query{
		Type:     plugin.QueryTypeInput,
		RawQuery: "2+2",
		Search:   "2+2",
	})
	time.Sleep(30 * time.Millisecond)

	if len(calculator.histories) != 1 {
		t.Fatalf("calculator histories = %#v", calculator.histories)
	}
	api.mu.Lock()
	saved := api.settings["calculatorHistories"]
	api.mu.Unlock()
	if saved != "" {
		t.Fatalf("duplicate calculator history was persisted: %s", saved)
	}
}

func TestCalculatorImplementsQueryResultRestorer(t *testing.T) {
	var _ plugin.QueryResultRestorer = (*CalculatorPlugin)(nil)
}

func TestCalculatorMRURestoreRecalculatesExpression(t *testing.T) {
	calculator := &CalculatorPlugin{api: &calculatorTestAPI{settings: map[string]string{}}}
	restored, err := calculator.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{
		Data: common.ContextData{"query": "1+1"},
	})
	if err != nil {
		t.Fatalf("restore calculator: %v", err)
	}
	if p := restored.Payloads; len(p) != 1 || p[0].Type != plugin.ResultPayloadText || p[0].Text != "2" {
		t.Fatalf("text payload: %+v", p)
	}
	if restored.IdentityKey != calculatorExpressionIdentityKey("1+1") || restored.Restore == nil || restored.Restore.Data["query"] != "1+1" {
		t.Fatalf("restored calculator = %#v", restored)
	}
	if _, err := calculator.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{}); err == nil {
		t.Fatal("empty context should fail restore")
	}
	if _, err := calculator.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{
		Data: common.ContextData{"query": "not-an-expression"},
	}); err == nil {
		t.Fatal("invalid expression should fail restore")
	}
}

func TestCalculateScientificNotation(t *testing.T) {
	tests := []struct {
		expression string
		expected   string
	}{
		{expression: "2.7e4 / 15", expected: "1800"},
		{expression: "2.3E-2", expected: "0.023"},
		{expression: "2.3e-2", expected: "0.023"},
		{expression: "1e+5 + 2e4", expected: "120000"},
		{expression: "-2.5e3", expected: "-2500"},
		{expression: "2e3^2", expected: "4000000"},
		{expression: "sqrt(1e4)", expected: "100"},
		{expression: "1e-500 * 1e500", expected: "1"},
		{expression: "1e3 + e", expected: "1002.718281828459045"},
		{expression: "2 * e", expected: "5.43656365691809"},
		{expression: "e^2", expected: "7.3890560989306495"},
	}

	for _, test := range tests {
		result, err := Calculate(test.expression, ",", ".")
		if err != nil {
			t.Fatalf("Calculate(%q) returned an error: %v", test.expression, err)
		}
		if result.String() != test.expected {
			t.Errorf("Calculate(%q) = %s, expected %s", test.expression, result, test.expected)
		}
	}

	euResult, err := Calculate("2,7e4 / 15", ".", ",")
	if err != nil {
		t.Fatalf("Calculate EU scientific notation returned an error: %v", err)
	}
	if euResult.String() != "1800" {
		t.Fatalf("Calculate EU scientific notation = %s, expected 1800", euResult)
	}

	invalidExprs := []string{
		"1e",
		"1e+",
		"1e-",
		"1e 4",
		"1e2e3",
		"1e2.5",
		"2e",
		"1e1001",
		"1e-1001",
		"1e999999999",
	}
	for _, expr := range invalidExprs {
		if result, err := Calculate(expr, ",", "."); err == nil {
			t.Errorf("Calculate(%q) unexpectedly succeeded with %s", expr, result)
		}
	}
}

func TestCalculatorQueryScientificNotation(t *testing.T) {
	api := &calculatorTestAPI{settings: map[string]string{
		"DecimalSeparator":   "Dot",
		"ThousandsSeparator": "Comma",
	}}
	calculator := &CalculatorPlugin{api: api, debounceInterval: time.Hour}
	t.Cleanup(func() {
		if calculator.debounceTimer != nil {
			calculator.debounceTimer.Stop()
		}
	})

	cases := []struct {
		query string
		title string
	}{
		{query: "2.7e4 / 15", title: "1,800"},
		{query: "2.7e4", title: "27,000"},
		{query: "2.3E-2", title: "0.023"},
	}
	for _, tc := range cases {
		response := calculator.Query(context.Background(), plugin.Query{
			Type:     plugin.QueryTypeInput,
			RawQuery: tc.query,
			Search:   tc.query,
		})
		if len(response.Results) != 1 || response.Results[0].Title != tc.title {
			t.Fatalf("Query(%q) = %#v, want title %q", tc.query, response.Results, tc.title)
		}
	}

	for _, nonTrigger := range []string{"e", "1e", "1234"} {
		response := calculator.Query(context.Background(), plugin.Query{
			Type:     plugin.QueryTypeInput,
			RawQuery: nonTrigger,
			Search:   nonTrigger,
		})
		if len(response.Results) != 0 {
			t.Fatalf("Query(%q) unexpectedly returned %#v", nonTrigger, response.Results)
		}
	}
}
