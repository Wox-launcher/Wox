package calc

import (
	"fmt"
	"math"
	"math/big"
)

const (
	// maxExactPowerBits bounds the numerator and denominator that Power computes exactly.
	// It covers every integer within float64 range and keeps later arithmetic cheap.
	maxExactPowerBits = 2048
	// maxExactBaseDenominatorBits separates typed fractions (1.05, 2/3) from rounded
	// values such as sqrt(17) or pi, whose rounding error an exact power would expose.
	maxExactBaseDenominatorBits = 32
)

// Arithmetic returns a new exact value, leaving operands reusable by both parsers.
func Arithmetic(op string, left, right *big.Rat) (*big.Rat, error) {
	switch op {
	case "+":
		return new(big.Rat).Add(left, right), nil
	case "-":
		return new(big.Rat).Sub(left, right), nil
	case "*":
		return new(big.Rat).Mul(left, right), nil
	case "/":
		if right.Sign() == 0 {
			return nil, fmt.Errorf("division by zero")
		}
		return new(big.Rat).Quo(left, right), nil
	default:
		return nil, fmt.Errorf("unsupported arithmetic operator %s", op)
	}
}

// Power raises base to exponent. Integer exponents are computed exactly within the
// limits above, because float64 keeps only about 17 significant digits of results
// such as 3^40. Everything else keeps the float64 result.
func Power(base, exponent *big.Rat) (*big.Rat, error) {
	x, _ := base.Float64()
	y, _ := exponent.Float64()
	// Evaluated first so the accepted range stays that of float64: 0^-1 and 2^1024 are still errors.
	approximate, err := RatFromFloat(math.Pow(x, y))
	if err != nil {
		return nil, err
	}
	if !exponent.IsInt() || math.Abs(y) > maxExactPowerBits || base.Denom().BitLen() > maxExactBaseDenominatorBits {
		return approximate, nil
	}

	n := new(big.Int).Abs(exponent.Num())
	bits := int64(max(base.Num().BitLen(), base.Denom().BitLen()))
	if bits*n.Int64() > maxExactPowerBits {
		return approximate, nil
	}
	result := new(big.Rat).SetFrac(new(big.Int).Exp(base.Num(), n, nil), new(big.Int).Exp(base.Denom(), n, nil))
	if exponent.Sign() < 0 {
		result.Inv(result)
	}
	return result, nil
}
