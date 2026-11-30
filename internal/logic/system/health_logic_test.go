package system

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/xiaohang92/malaysia-open-data-api/internal/config"
	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
)

func TestHealthUsesLatestRunAndLatestSuccessSeparately(t *testing.T) {
	now := time.Now().UTC()
	prices := &healthFuelPrices{latest: time.Date(1999, 1, 4, 0, 0, 0, 0, time.UTC)}
	runs := &healthIngestRuns{
		latest:  &model.IngestRun{Status: "failed"},
		success: &model.IngestRun{Status: "success", FinishedAt: now.Add(-time.Hour)},
	}
	ctx := &svc.ServiceContext{
		Config:         config.Config{Ingest: config.IngestConfig{StaleAfterHours: 2}},
		FuelPriceModel: prices, IngestRunModel: runs,
	}
	resp, err := NewHealthLogic(context.Background(), ctx).Health()
	if err != nil {
		t.Fatal(err)
	}
	item := resp.Datasets[0]
	if resp.Status != "ok" || item.Stale || item.LastRunStatus != "failed" || item.DataAsOf != "1999-01-04" {
		t.Errorf("health = %+v", resp)
	}
	if item.IngestedAt != runs.success.FinishedAt.Format(time.RFC3339) {
		t.Errorf("ingested_at = %q", item.IngestedAt)
	}

	runs.success.FinishedAt = now.Add(-3 * time.Hour)
	resp, err = NewHealthLogic(context.Background(), ctx).Health()
	if err != nil || resp.Status != "degraded" || !resp.Datasets[0].Stale {
		t.Fatalf("stale health = %+v, %v", resp, err)
	}
}

func TestHealthWithoutSuccessfulRunIsStale(t *testing.T) {
	ctx := &svc.ServiceContext{
		Config:         config.Config{Ingest: config.IngestConfig{StaleAfterHours: 8}},
		FuelPriceModel: &healthFuelPrices{},
		IngestRunModel: &healthIngestRuns{latest: &model.IngestRun{Status: "failed"}, successErr: model.ErrNotFound},
	}
	resp, err := NewHealthLogic(context.Background(), ctx).Health()
	if err != nil {
		t.Fatal(err)
	}
	item := resp.Datasets[0]
	if resp.Status != "degraded" || !item.Stale || item.LastRunStatus != "failed" || item.IngestedAt != "" {
		t.Errorf("health = %+v", resp)
	}
}

func TestHealthDatabaseErrorsReturnDegradedResponse(t *testing.T) {
	ctx := &svc.ServiceContext{
		Config:         config.Config{Ingest: config.IngestConfig{StaleAfterHours: 8}},
		FuelPriceModel: &healthFuelPrices{err: errors.New("database unavailable")},
		IngestRunModel: &healthIngestRuns{latestErr: errors.New("database unavailable"), successErr: errors.New("database unavailable")},
	}
	resp, err := NewHealthLogic(context.Background(), ctx).Health()
	if err != nil {
		t.Fatalf("Health() returned error: %v", err)
	}
	if resp.Status != "degraded" || !resp.Datasets[0].Stale {
		t.Errorf("health = %+v, want degraded", resp)
	}
}

type healthFuelPrices struct {
	latest time.Time
	err    error
}

func (m *healthFuelPrices) LatestDate(context.Context, string, []string) (time.Time, error) {
	if m.err != nil {
		return time.Time{}, m.err
	}
	if m.latest.IsZero() {
		return time.Time{}, model.ErrNotFound
	}
	return m.latest, nil
}
func (*healthFuelPrices) ListByDate(context.Context, time.Time, string, []string) ([]model.FuelPrice, error) {
	return nil, nil
}
func (*healthFuelPrices) History(context.Context, string, string, *time.Time, *time.Time, int, int) ([]model.FuelPrice, int64, error) {
	return nil, 0, nil
}
func (*healthFuelPrices) ListAllForDataset(context.Context) ([]model.FuelPrice, error) {
	return nil, nil
}
func (*healthFuelPrices) ApplyIngest(context.Context, []model.FuelPrice, *model.IngestRun) error {
	return nil
}

type healthIngestRuns struct {
	latest, success *model.IngestRun
	latestErr       error
	successErr      error
}

func (m *healthIngestRuns) LatestForDataset(context.Context, string) (*model.IngestRun, error) {
	if m.latestErr != nil {
		return nil, m.latestErr
	}
	if m.latest == nil {
		return nil, model.ErrNotFound
	}
	return m.latest, nil
}
func (m *healthIngestRuns) LatestSuccessfulForDataset(context.Context, string) (*model.IngestRun, error) {
	if m.successErr != nil {
		return nil, m.successErr
	}
	if m.success == nil {
		return nil, model.ErrNotFound
	}
	return m.success, nil
}
