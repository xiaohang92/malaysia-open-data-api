package domain

import (
	"testing"
)

func TestFuelCodes(t *testing.T) {
	codes := FuelCodes()
	want := []string{"ron95", "ron97", "diesel", "diesel_eastmsia", "ron95_budi95", "ron95_skps", "diesel_skds", "diesel_budi"}
	if len(codes) != len(want) {
		t.Fatalf("FuelCodes() returned %d entries, want %d", len(codes), len(want))
	}
	for i, code := range want {
		if codes[i].Code != code || !IsFuelCode(code) {
			t.Errorf("fuel code at index %d = %q, want %q", i, codes[i].Code, code)
		}
	}
	if IsFuelCode("ron100") {
		t.Fatal("IsFuelCode(ron100) = true, want false")
	}
}

func TestIsSeriesType(t *testing.T) {
	for _, series := range []string{"level", "change_weekly"} {
		if !IsSeriesType(series) {
			t.Errorf("IsSeriesType(%q) = false", series)
		}
	}
	if IsSeriesType("change-weekly") {
		t.Fatal("IsSeriesType(change-weekly) = true, want false")
	}
}

func TestParseDate(t *testing.T) {
	got, err := ParseDate("1999-01-01")
	if err != nil || got.Format("2006-01-02") != "1999-01-01" {
		t.Fatalf("ParseDate() = %v, %v", got, err)
	}
	for _, value := range []string{"1999-1-01", "1999-02-29", "not-a-date"} {
		if _, err := ParseDate(value); err == nil {
			t.Errorf("ParseDate(%q) succeeded, want error", value)
		}
	}
}

func TestParsePriceCents(t *testing.T) {
	for _, test := range []struct {
		value string
		want  int64
	}{
		{value: "4.0", want: 400},
		{value: "-0.029999999999999805", want: -3},
	} {
		got, err := ParsePriceCents(test.value)
		if err != nil || got != test.want {
			t.Errorf("ParsePriceCents(%q) = %d, %v; want %d", test.value, got, err, test.want)
		}
	}
	for _, value := range []string{"3.471", "1.005", "-1.005", "", "1e2", "1.", "+-1"} {
		if _, err := ParsePriceCents(value); err == nil {
			t.Errorf("ParsePriceCents(%q) succeeded, want error", value)
		}
	}
}
