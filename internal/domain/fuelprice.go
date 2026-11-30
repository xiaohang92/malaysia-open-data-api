package domain

import (
	"fmt"
	"math/big"
	"strings"
	"time"
)

type FuelCode struct {
	Code          string
	Label         string
	AvailableFrom string
	Note          string
}

func FuelCodes() []FuelCode {
	return []FuelCode{
		{Code: "ron95", Label: "RON95", AvailableFrom: "2017-03-30", Note: "Since 2025-09-30: general market price"},
		{Code: "ron97", Label: "RON97", AvailableFrom: "2017-03-30"},
		{Code: "diesel", Label: "Diesel (Peninsular Malaysia)", AvailableFrom: "2017-03-30", Note: "Subsidy ended on 2024-06-10"},
		{Code: "diesel_eastmsia", Label: "Diesel (East Malaysia)", AvailableFrom: "2017-03-30", Note: "Meaning changed on 2024-06-10 and 2026-07-01, see docs"},
		{Code: "ron95_budi95", Label: "RON95 BUDI 95", AvailableFrom: "2025-09-30"},
		{Code: "ron95_skps", Label: "RON95 SKPS", AvailableFrom: "2025-09-30"},
		{Code: "diesel_skds", Label: "Diesel SKDS", AvailableFrom: "2024-06-10", Note: "Meaning is inferred; see docs"},
		{Code: "diesel_budi", Label: "Diesel BUDI Diesel", AvailableFrom: "2026-07-01", Note: "Meaning is inferred; see docs"},
	}
}

func IsFuelCode(code string) bool {
	for _, fuel := range FuelCodes() {
		if fuel.Code == code {
			return true
		}
	}
	return false
}

func IsSeriesType(series string) bool {
	return series == "level" || series == "change_weekly"
}

func ParseDate(value string) (time.Time, error) {
	date, err := time.Parse("2006-01-02", value)
	if err != nil || date.Format("2006-01-02") != value {
		return time.Time{}, fmt.Errorf("invalid date %q: expected YYYY-MM-DD", value)
	}
	return date, nil
}

// ParsePriceCents parses a decimal string, rounds half away from zero, and rejects values
// whose distance from the rounded value is at least RM 0.001.
func ParsePriceCents(value string) (int64, error) {
	if !isDecimal(value) {
		return 0, fmt.Errorf("invalid decimal %q", value)
	}
	raw, ok := new(big.Rat).SetString(value)
	if !ok {
		return 0, fmt.Errorf("invalid decimal %q", value)
	}

	negative := raw.Sign() < 0
	abs := new(big.Rat).Abs(raw)
	scaled := new(big.Rat).Mul(abs, big.NewRat(100, 1))
	quotient := new(big.Int).Quo(scaled.Num(), scaled.Denom())
	remainder := new(big.Int).Rem(scaled.Num(), scaled.Denom())
	if new(big.Int).Mul(remainder, big.NewInt(2)).Cmp(scaled.Denom()) >= 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	if negative {
		quotient.Neg(quotient)
	}
	if !quotient.IsInt64() {
		return 0, fmt.Errorf("decimal %q is out of range", value)
	}
	cents := quotient.Int64()

	rounded := big.NewRat(cents, 100)
	difference := new(big.Rat).Sub(raw, rounded)
	if difference.Sign() < 0 {
		difference.Neg(difference)
	}
	if difference.Cmp(big.NewRat(1, 1000)) >= 0 {
		return 0, fmt.Errorf("decimal %q differs from two decimal places by at least 0.001", value)
	}
	return cents, nil
}

func isDecimal(value string) bool {
	if strings.HasPrefix(value, "-") || strings.HasPrefix(value, "+") {
		value = value[1:]
	}
	if value == "" {
		return false
	}
	point, digits := false, 0
	for _, r := range value {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '.' && !point:
			point = true
		default:
			return false
		}
	}
	return digits > 0 && (!point || !strings.HasSuffix(value, "."))
}
