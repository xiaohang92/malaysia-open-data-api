package fuelprice

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestParseSample(t *testing.T) {
	rows, warnings := parseFixture(t, "fuelprice_sample.csv")
	if len(rows) != 260 {
		t.Fatalf("parsed %d records, want 260", len(rows))
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
}

func TestParseSyntheticFixtures(t *testing.T) {
	tests := []struct {
		name string
		want int
		fail bool
	}{
		{name: "synthetic_empty_cell.csv", want: 31},
		{name: "synthetic_revised.csv", want: 32},
		{name: "synthetic_extra_column.csv", want: 32},
		{name: "synthetic_shuffled.csv", want: 260},
		{name: "synthetic_bad_date.csv", fail: true},
		{name: "synthetic_header_missing.csv", fail: true},
		{name: "synthetic_precision_3dp.csv", fail: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rows, warnings, err := parseFixtureResult(t, test.name)
			if test.fail {
				if err == nil {
					t.Fatal("Parse() succeeded, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(): %v", err)
			}
			if len(rows) != test.want {
				t.Errorf("parsed %d records, want %d", len(rows), test.want)
			}
			if test.name == "synthetic_extra_column.csv" && !slices.Contains(warnings, "unknown column: ron100") {
				t.Errorf("warnings = %v, want unknown ron100", warnings)
			}
		})
	}
}

func TestParseIsIndependentOfRowOrder(t *testing.T) {
	original, _ := parseFixture(t, "fuelprice_sample.csv")
	shuffled, _ := parseFixture(t, "synthetic_shuffled.csv")
	less := func(a, b Record) int {
		if a.EffectiveDate != b.EffectiveDate {
			return strings.Compare(a.EffectiveDate, b.EffectiveDate)
		}
		if a.SeriesType != b.SeriesType {
			return strings.Compare(a.SeriesType, b.SeriesType)
		}
		return strings.Compare(a.FuelCode, b.FuelCode)
	}
	slices.SortFunc(original, less)
	slices.SortFunc(shuffled, less)
	if !slices.Equal(original, shuffled) {
		t.Fatal("parsed records differ when source rows are shuffled")
	}
}

func TestParseRejectsDuplicateRecordAndMalformedShape(t *testing.T) {
	input := "series_type,date,ron95,ron97,diesel\nlevel,1999-01-01,1.00,,\nlevel,1999-01-01,2.00,,\n"
	if _, _, err := Parse(strings.NewReader(input)); err == nil {
		t.Fatal("Parse() accepted duplicate natural key")
	}
	input = "series_type,date,ron95,ron97,diesel\nlevel,1999-01-01,1.00\n"
	if _, _, err := Parse(strings.NewReader(input)); err == nil {
		t.Fatal("Parse() accepted row with wrong field count")
	}
}

func parseFixture(t *testing.T, name string) ([]Record, []string) {
	t.Helper()
	rows, warnings, err := parseFixtureResult(t, name)
	if err != nil {
		t.Fatalf("Parse(%s): %v", name, err)
	}
	return rows, warnings
}

func parseFixtureResult(t *testing.T, name string) ([]Record, []string, error) {
	t.Helper()
	file, err := os.Open("../../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	return Parse(file)
}
