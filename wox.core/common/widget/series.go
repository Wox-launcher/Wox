package widget

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// ValidateSeries keeps the compact sampled-line format independent of WoxView chart props.
func (c Chart) ValidateSeries() error {
	if c.Type != LineChart || c.Series == nil || len(c.Props) != 0 || c.Series.Points != nil && c.Series.Values != nil {
		return fmt.Errorf("invalid widget line series")
	}
	return nil
}

const maxSeriesReadings = 120

func copySample[T int64 | float64](value *T) *T {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

// Normalized bounds cached data and paint work. Timed buckets retain extrema and gaps in chronological order.
func (s LineSeries) Normalized() LineSeries {
	finite := func(v *float64) bool { return v == nil || !math.IsNaN(*v) && !math.IsInf(*v, 0) }
	if !finite(s.Min) {
		s.Min = nil
	}
	if !finite(s.Max) {
		s.Max = nil
	}
	if !finite(s.ReferenceLine) {
		s.ReferenceLine = nil
	}
	if s.Min != nil && s.Max != nil && *s.Min >= *s.Max {
		s.Min, s.Max = nil, nil
	}
	if s.Start != nil && s.End != nil && *s.Start >= *s.End {
		s.Start, s.End = nil, nil
	}
	s.Min, s.Max, s.ReferenceLine = copySample(s.Min), copySample(s.Max), copySample(s.ReferenceLine)
	s.Start, s.End = copySample(s.Start), copySample(s.End)
	if s.Points == nil {
		values := make([]*float64, 0, min(len(s.Values), maxSeriesReadings))
		for i := len(s.Values) - 1; i >= 0 && len(values) < maxSeriesReadings; i-- {
			if finite(s.Values[i]) {
				values = append(values, copySample(s.Values[i]))
			}
		}
		slices.Reverse(values)
		s.Values = values
		s.Start, s.End = nil, nil
		return s
	}
	points := slices.DeleteFunc(slices.Clone(s.Points), func(p TimedPoint) bool { return !finite(p.Value) })
	slices.SortStableFunc(points, func(a, b TimedPoint) int { return cmp.Compare(a.Time, b.Time) })
	// Keep the nearest sample outside either edge for line interpolation.
	if s.Start != nil {
		i, _ := slices.BinarySearchFunc(points, *s.Start, func(p TimedPoint, t int64) int { return cmp.Compare(p.Time, t) })
		points = points[max(0, i-1):]
	}
	if s.End != nil {
		i, _ := slices.BinarySearchFunc(points, *s.End, func(p TimedPoint, t int64) int { return cmp.Compare(p.Time, t) })
		points = points[:min(len(points), i+1)]
	}
	// Copy only displayed readings; a narrow time window must not retain the provider's full sample array.
	if len(points) <= maxSeriesReadings {
		s.Points = slices.Clone(points)
		for i := range s.Points {
			s.Points[i].Value = copySample(s.Points[i].Value)
		}
		return s
	}
	// Two extrema per bucket may each need a preceding gap marker. Leave room
	// for both endpoints and the final gap, even for an alternating sparse signal.
	const buckets = (maxSeriesReadings - 3) / 4
	reduced := []TimedPoint{points[0]}
	lastIndex := 0
	appendReading := func(index int) {
		if points[lastIndex].Value != nil && points[index].Value != nil {
			for _, p := range points[lastIndex+1 : index] {
				if p.Value == nil {
					reduced = append(reduced, p)
					break
				}
			}
		}
		reduced = append(reduced, points[index])
		lastIndex = index
	}
	span := float64(points[len(points)-1].Time) - float64(points[0].Time)
	bucket := func(i int) int {
		if span == 0 {
			return i * buckets / len(points)
		}
		return min(buckets-1, int((float64(points[i].Time)-float64(points[0].Time))/span*buckets))
	}
	for first := 1; first < len(points)-1; {
		b := bucket(first)
		low, high, end := -1, -1, first
		for end < len(points)-1 && bucket(end) == b {
			if v := points[end].Value; v != nil {
				if low < 0 || *v < *points[low].Value {
					low = end
				}
				if high < 0 || *v > *points[high].Value {
					high = end
				}
			}
			end++
		}
		if low >= 0 {
			appendReading(min(low, high))
			if low != high {
				appendReading(max(low, high))
			}
		}
		first = end
	}
	appendReading(len(points) - 1)
	for i := range reduced {
		reduced[i].Value = copySample(reduced[i].Value)
	}
	s.Points = reduced
	return s
}
