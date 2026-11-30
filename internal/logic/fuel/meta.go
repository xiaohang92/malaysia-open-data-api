package fuel

import (
	"context"
	"errors"
	"time"

	"github.com/xiaohang92/malaysia-open-data-api/internal/domain"
	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
	"github.com/xiaohang92/malaysia-open-data-api/internal/types"
)

const (
	fuelpriceDataset = "fuelprice"
	fuelpriceSource  = "Ministry of Finance, Malaysia via data.gov.my"
	fuelpriceLicense = "CC BY 4.0"
)

func fuelMeta(ctx context.Context, svcCtx *svc.ServiceContext) (types.Meta, error) {
	meta := types.Meta{Source: fuelpriceSource, License: fuelpriceLicense}
	fuelCodes := make([]string, 0, len(domain.FuelCodes()))
	for _, fuel := range domain.FuelCodes() {
		fuelCodes = append(fuelCodes, fuel.Code)
	}
	var latest time.Time
	for _, series := range []string{"level", "change_weekly"} {
		date, err := svcCtx.FuelPriceModel.LatestDate(ctx, series, fuelCodes)
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				continue
			}
			return types.Meta{}, err
		}
		if latest.IsZero() || date.After(latest) {
			latest = date
		}
	}
	if !latest.IsZero() {
		meta.DataAsOf = latest.Format("2006-01-02")
	}
	run, err := svcCtx.IngestRunModel.LatestSuccessfulForDataset(ctx, fuelpriceDataset)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return types.Meta{}, err
	}
	if run != nil {
		meta.IngestedAt = run.FinishedAt.UTC().Format(time.RFC3339)
	}
	return meta, nil
}
