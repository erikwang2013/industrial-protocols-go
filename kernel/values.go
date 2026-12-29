// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package kernel

import "math"

// ToUint converts common integer and float metadata values to uint64.
// Negative and non-integral numbers, strings and bools are rejected.
func ToUint(v any) (uint64, bool) {
	switch n := v.(type) {
	case int:
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	case int8:
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	case int16:
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	case int32:
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	case int64:
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	case uint:
		return uint64(n), true
	case uint8:
		return uint64(n), true
	case uint16:
		return uint64(n), true
	case uint32:
		return uint64(n), true
	case uint64:
		return n, true
	case float32:
		return floatToUint(float64(n))
	case float64:
		return floatToUint(n)
	}
	return 0, false
}

func floatToUint(f float64) (uint64, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || math.Trunc(f) != f || f >= float64(1<<64) {
		return 0, false
	}
	return uint64(f), true
}
