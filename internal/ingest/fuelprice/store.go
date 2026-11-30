package fuelprice

import (
	"context"
	"fmt"
	"math"

	"github.com/xiaohang92/malaysia-open-data-api/internal/domain"
	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
	"github.com/zeromicro/go-zero/core/logx"
)

type Store struct {
	model storeModel
}

type storeModel interface {
	ListAllForDataset(context.Context) ([]model.FuelPrice, error)
	ApplyIngest(context.Context, []model.FuelPrice, *model.IngestRun) error
}

func NewStore(priceModel storeModel) *Store {
	return &Store{model: priceModel}
}

func (s *Store) Apply(ctx context.Context, records []Record, run *model.IngestRun) error {
	if run == nil {
		return fmt.Errorf("ingest run is nil")
	}
	existing, err := s.model.ListAllForDataset(ctx)
	if err != nil {
		return fmt.Errorf("list stored fuel prices: %w", err)
	}
	changes, counts, revisions, err := compare(existing, records)
	if err != nil {
		return err
	}
	run.RowsParsed = uint64(len(records))
	run.RowsInserted = counts.inserted
	run.RowsUpdated = counts.updated
	run.RowsUnchanged = counts.unchanged
	run.RowsMissingUpstream = counts.missing
	if err := s.model.ApplyIngest(ctx, changes, run); err != nil {
		return fmt.Errorf("apply fuel price ingest: %w", err)
	}
	logger := logx.WithContext(ctx)
	for _, revision := range revisions {
		logger.Infow("warning: upstream fuel price revised", logx.Field("effective_date", revision.key.date), logx.Field("series_type", revision.key.series), logx.Field("fuel_code", revision.key.fuel), logx.Field("old_value_rm", revision.oldValue), logx.Field("new_value_rm", revision.newValue))
	}
	if counts.missing > 0 {
		logger.Infow("warning: stored fuel prices missing from upstream response", logx.Field("count", counts.missing))
	}
	return nil
}

type priceKey struct{ date, series, fuel string }

type comparisonCounts struct{ inserted, updated, unchanged, missing uint64 }

type priceRevision struct {
	key                priceKey
	oldValue, newValue float64
}

func compare(existing []model.FuelPrice, records []Record) ([]model.FuelPrice, comparisonCounts, []priceRevision, error) {
	stored := make(map[priceKey]model.FuelPrice, len(existing))
	for _, row := range existing {
		key := priceKey{row.EffectiveDate.Format("2006-01-02"), row.SeriesType, row.FuelCode}
		stored[key] = row
	}
	seen := make(map[priceKey]struct{}, len(records))
	changes := make([]model.FuelPrice, 0, len(records))
	revisions := make([]priceRevision, 0)
	var counts comparisonCounts
	for _, record := range records {
		date, err := domain.ParseDate(record.EffectiveDate)
		if err != nil {
			return nil, comparisonCounts{}, nil, err
		}
		if !domain.IsSeriesType(record.SeriesType) || !domain.IsFuelCode(record.FuelCode) {
			return nil, comparisonCounts{}, nil, fmt.Errorf("invalid fuel price key %s/%s/%s", record.EffectiveDate, record.SeriesType, record.FuelCode)
		}
		key := priceKey{record.EffectiveDate, record.SeriesType, record.FuelCode}
		if _, duplicate := seen[key]; duplicate {
			return nil, comparisonCounts{}, nil, fmt.Errorf("duplicate fuel price key %s/%s/%s", key.date, key.series, key.fuel)
		}
		seen[key] = struct{}{}
		value := float64(record.ValueCents) / 100
		previous, found := stored[key]
		if !found {
			counts.inserted++
			changes = append(changes, model.FuelPrice{EffectiveDate: date, SeriesType: record.SeriesType, FuelCode: record.FuelCode, ValueRm: value})
			continue
		}
		if int64(math.Round(previous.ValueRm*100)) == record.ValueCents {
			counts.unchanged++
			continue
		}
		counts.updated++
		changes = append(changes, model.FuelPrice{Id: previous.Id, EffectiveDate: date, SeriesType: record.SeriesType, FuelCode: record.FuelCode, ValueRm: value})
		revisions = append(revisions, priceRevision{key: key, oldValue: previous.ValueRm, newValue: value})
	}
	for key := range stored {
		if _, present := seen[key]; !present {
			counts.missing++
		}
	}
	return changes, counts, revisions, nil
}
