package view

import "math"

// Convert each sRGB channel once, outside the per-pixel contrast calculation.
var catalogIconLinearRGB = func() [256]float64 {
	var table [256]float64
	for i := range table {
		v := float64(i) / 255
		if v <= 0.04045 {
			table[i] = v / 12.92
		} else {
			table[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return table
}()

func catalogIconLuminance(r, g, b uint8) float64 {
	return 0.2126*catalogIconLinearRGB[r] + 0.7152*catalogIconLinearRGB[g] + 0.0722*catalogIconLinearRGB[b]
}
