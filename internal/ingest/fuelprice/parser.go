package fuelprice

import (
	"encoding/csv"
	"fmt"
	"io"

	"github.com/xiaohang92/malaysia-open-data-api/internal/domain"
)

type Record struct {
	EffectiveDate string
	SeriesType    string
	FuelCode      string
	ValueCents    int64
}

func Parse(r io.Reader) ([]Record, []string, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		if err == io.EOF {
			return nil, nil, fmt.Errorf("missing CSV header")
		}
		return nil, nil, fmt.Errorf("read CSV header: %w", err)
	}
	columns := make(map[string]int, len(header))
	for i, name := range header {
		if _, exists := columns[name]; exists {
			return nil, nil, fmt.Errorf("duplicate CSV column %q", name)
		}
		columns[name] = i
	}
	for _, required := range []string{"series_type", "date", "ron95", "ron97", "diesel"} {
		if _, exists := columns[required]; !exists {
			return nil, nil, fmt.Errorf("missing required CSV column %q", required)
		}
	}

	fuels := domain.FuelCodes()
	knownFuelColumns := make(map[string]struct{}, len(fuels))
	for _, fuel := range fuels {
		knownFuelColumns[fuel.Code] = struct{}{}
	}
	warnings := make([]string, 0)
	for _, name := range header {
		if name == "series_type" || name == "date" {
			continue
		}
		if _, known := knownFuelColumns[name]; !known {
			warnings = append(warnings, "unknown column: "+name)
		}
	}
	for _, fuel := range fuels {
		code := fuel.Code
		if code == "ron95" || code == "ron97" || code == "diesel" {
			continue
		}
		if _, exists := columns[code]; !exists {
			warnings = append(warnings, "missing optional column: "+code)
		}
	}

	rows := make([]Record, 0)
	type recordKey struct{ date, series, fuel string }
	seen := make(map[recordKey]struct{})
	line := 1
	for {
		fields, err := reader.Read()
		if err == io.EOF {
			break
		}
		line++
		if err != nil {
			return nil, nil, fmt.Errorf("read CSV row %d: %w", line, err)
		}
		if len(fields) != len(header) {
			return nil, nil, fmt.Errorf("CSV row %d has %d fields, want %d", line, len(fields), len(header))
		}
		series := fields[columns["series_type"]]
		if !domain.IsSeriesType(series) {
			return nil, nil, fmt.Errorf("CSV row %d: invalid series_type %q", line, series)
		}
		date, err := domain.ParseDate(fields[columns["date"]])
		if err != nil {
			return nil, nil, fmt.Errorf("CSV row %d: %w", line, err)
		}
		for _, fuel := range fuels {
			code := fuel.Code
			index, exists := columns[code]
			if !exists {
				continue
			}
			value := fields[index]
			if value == "" {
				continue
			}
			cents, err := domain.ParsePriceCents(value)
			if err != nil {
				return nil, nil, fmt.Errorf("CSV row %d column %s: %w", line, code, err)
			}
			record := Record{EffectiveDate: date.Format("2006-01-02"), SeriesType: series, FuelCode: code, ValueCents: cents}
			key := recordKey{date: record.EffectiveDate, series: record.SeriesType, fuel: record.FuelCode}
			if _, exists := seen[key]; exists {
				return nil, nil, fmt.Errorf("CSV row %d duplicates record %s/%s/%s", line, record.EffectiveDate, record.SeriesType, record.FuelCode)
			}
			seen[key] = struct{}{}
			rows = append(rows, record)
		}
	}
	return rows, warnings, nil
}
