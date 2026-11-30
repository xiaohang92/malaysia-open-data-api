package fuelprice

import (
	"testing"
	"time"

	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
)

func TestCompareClassifiesChangesByCents(t *testing.T) {
	date := time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC)
	existing := []model.FuelPrice{
		{Id: 10, EffectiveDate: date, SeriesType: "level", FuelCode: "ron95", ValueRm: 1.10},
		{Id: 11, EffectiveDate: date, SeriesType: "level", FuelCode: "ron97", ValueRm: 1.20},
		{Id: 12, EffectiveDate: date, SeriesType: "level", FuelCode: "diesel", ValueRm: 1.30},
	}
	records := []Record{
		{EffectiveDate: "1999-01-01", SeriesType: "level", FuelCode: "ron95", ValueCents: 110},
		{EffectiveDate: "1999-01-01", SeriesType: "level", FuelCode: "ron97", ValueCents: 125},
		{EffectiveDate: "1999-01-02", SeriesType: "level", FuelCode: "diesel", ValueCents: 130},
	}
	changes, counts, revisions, err := compare(existing, records)
	if err != nil {
		t.Fatal(err)
	}
	if counts != (comparisonCounts{inserted: 1, updated: 1, unchanged: 1, missing: 1}) {
		t.Errorf("counts = %+v", counts)
	}
	if len(changes) != 2 || len(revisions) != 1 {
		t.Fatalf("got %d changed rows and %d revisions, want 2 and 1", len(changes), len(revisions))
	}
	if changes[0].Id != 11 || changes[0].ValueRm != 1.25 || changes[1].Id != 0 {
		t.Errorf("changes = %+v", changes)
	}
}

func TestCompareRejectsDuplicateAndInvalidInput(t *testing.T) {
	duplicate := []Record{
		{EffectiveDate: "1999-01-01", SeriesType: "level", FuelCode: "ron95", ValueCents: 100},
		{EffectiveDate: "1999-01-01", SeriesType: "level", FuelCode: "ron95", ValueCents: 101},
	}
	if _, _, _, err := compare(nil, duplicate); err == nil {
		t.Fatal("compare accepted duplicate key")
	}
	invalid := []Record{{EffectiveDate: "1999-02-30", SeriesType: "level", FuelCode: "ron95", ValueCents: 100}}
	if _, _, _, err := compare(nil, invalid); err == nil {
		t.Fatal("compare accepted invalid date")
	}
}
