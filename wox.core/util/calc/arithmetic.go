package calc

import (
	"fmt"
	"math"
	"math/big"
)

// maxExactPowerBits bounds the numerator and denominator that Power computes exactly.
// It covers every integer within float64 range and keeps later arithmetic cheap.
const maxExactPowerBits = 2048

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

// Power raises base to exponent and reports whether the result is exact. With
// exactOperands, integer exponents are computed exactly within maxExactPowerBits,
// because float64 keeps only about 17 significant digits of results such as 3^40.
// Everything else keeps the float64 result: an exact power of a rounded operand
// such as sqrt(17) would expose its rounding error.
func Power(base, exponent *big.Rat, exactOperands bool) (*big.Rat, bool, error) {
	x, _ := base.Float64()
	y, _ := exponent.Float64()
	// Evaluated first so the accepted range stays that of float64: 0^-1 and 2^1024 are still errors.
	approximate, err := RatFromFloat(math.Pow(x, y))
	if err != nil {
		return nil, false, err
	}
	if !exactOperands || !exponent.IsInt() {
		return approximate, false, nil
	}
	if base.IsInt() && base.Num().BitLen() <= 1 {
		// Powers of 0, 1 and -1 stay small for any exponent, and only its parity matters.
		if exponent.Sign() == 0 || (base.Sign() != 0 && exponent.Num().Bit(0) == 0) {
			return big.NewRat(1, 1), true, nil
		}
		return new(big.Rat).Set(base), true, nil
	}
	if math.Abs(y) > maxExactPowerBits {
		return approximate, false, nil
	}

	n := new(big.Int).Abs(exponent.Num())
	numerator, ok := boundedPower(base.Num(), n)
	if !ok {
		return approximate, false, nil
	}
	denominator, ok := boundedPower(base.Denom(), n)
	if !ok {
		return approximate, false, nil
	}
	result := new(big.Rat).SetFrac(numerator, denominator)
	if exponent.Sign() < 0 {
		result.Inv(result)
	}
	return result, true, nil
}

// boundedPower returns x^n unless it needs more than maxExactPowerBits. n must not exceed maxExactPowerBits.
func boundedPower(x, n *big.Int) (*big.Int, bool) {
	// x^n has at least (bits-1)*n+1 bits, so results far over the limit are never computed.
	if x.Sign() != 0 && int64(x.BitLen()-1)*n.Int64()+1 > maxExactPowerBits {
		return nil, false
	}
	result := new(big.Int).Exp(x, n, nil)
	return result, result.BitLen() <= maxExactPowerBits
}

// SurvivesFloat reports whether value keeps all its digits when a function takes it as float64.
func SurvivesFloat(value *big.Rat) bool {
	f, _ := value.Float64()
	converted, err := RatFromFloat(f)
	return err == nil && converted.Cmp(value) == 0
}
