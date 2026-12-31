package calculator

import (
	"fmt"
	"math"
	"math/big"
	"strings"
	"wox/util/calc"

	"github.com/shopspring/decimal"
)

var functions = calc.Functions

// exactFunctions return one of their arguments or a nearby integer, so they add no rounding of their own.
var exactFunctions = map[string]bool{
	"abs":         true,
	"ceil":        true,
	"floor":       true,
	"max":         true,
	"min":         true,
	"round":       true,
	"roundtoeven": true,
	"trunc":       true,
}

// value is an intermediate result. rounded marks values that went through an
// approximate operation, so that an exact power does not expose their rounding error.
type value struct {
	number  *big.Rat
	rounded bool
}

func calculate(n *node) (value, error) {
	switch n.kind {
	case addNode, subNode, mulNode, divNode, powNode:
		left, err := calculate(n.left)
		if err != nil {
			return value{}, err
		}
		right, err := calculate(n.right)
		if err != nil {
			return value{}, err
		}
		if n.kind == powNode {
			return power(left, right)
		}
		result, err := calc.Arithmetic(string(n.kind), left.number, right.number)
		return value{number: result, rounded: left.rounded || right.rounded}, err
	case numNode:
		result, err := calc.RatFromDecimal(n.val)
		return value{number: result, rounded: n.rounded}, err
	case funcNode:
		var args []value
		for _, arg := range n.args {
			val, err := calculate(arg)
			if err != nil {
				return value{}, err
			}
			args = append(args, val)
		}
		if n.funcName == "pow" {
			return power(args[0], args[1])
		}
		return call(n.funcName, args)
	}
	return value{}, fmt.Errorf("unknown node type: %s", n.kind)
}

func power(base, exponent value) (value, error) {
	result, exact, err := calc.Power(base.number, exponent.number, !base.rounded && !exponent.rounded)
	return value{number: result, rounded: !exact}, err
}

func call(funcName string, args []value) (value, error) {
	rounded := !exactFunctions[funcName]
	numbers := make([]*big.Rat, len(args))
	for i, arg := range args {
		numbers[i] = arg.number
		rounded = rounded || arg.rounded || !calc.SurvivesFloat(arg.number)
	}
	result, err := calc.Call(funcName, numbers)
	return value{number: result, rounded: rounded}, err
}

func Calculate(expr string, thousandsSep, decimalSep string) (decimal.Decimal, error) {
	tokens, err := tokenize(expr, thousandsSep, decimalSep)
	if err != nil {
		return decimal.Zero, err
	}

	// Check if any identifier token is not a valid function name or constant
	for _, t := range tokens {
		if t.kind == identToken {
			// Check if it's a function name
			if _, ok := functions[t.str]; !ok {
				// If not a function, check if it's a constant
				if _, ok := map[string]float64{
					"e":       math.E,
					"pi":      math.Pi,
					"phi":     math.Phi,
					"sqrt2":   math.Sqrt2,
					"sqrte":   math.SqrtE,
					"sqrtpi":  math.SqrtPi,
					"sqrtphi": math.SqrtPhi,
					"ln2":     math.Ln2,
					"log2e":   math.Log2E,
					"ln10":    math.Ln10,
					"log10e":  math.Log10E,
				}[strings.ToLower(t.str)]; !ok {
					return decimal.Zero, fmt.Errorf("unknown identifier: %s", t.str)
				}
			}
		}
	}

	p := newParser(tokens)
	n, err := p.parse()
	if err != nil {
		return decimal.Zero, err
	}
	result, err := calculate(n)
	if err != nil {
		return decimal.Zero, err
	}
	return calc.DecimalFromRat(result.number)
}
