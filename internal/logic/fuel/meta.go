package fuel

import (
	"context"
	"errors"
	"time"

	"github.com/xiaohang92/malaysia-open-data-api/internal/errorx"
	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
	"github.com/xiaohang92/malaysia-open-data-api/internal/types"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	fuelpriceSource  = "Ministry of Finance, Malaysia via data.gov.my"
	fuelpriceLicense = "CC BY 4.0"
)

func fuelMeta(result model.FuelQueryResult) types.Meta {
	meta := types.Meta{Source: fuelpriceSource, License: fuelpriceLicense}
	if result.DataAsOf.Valid {
		meta.DataAsOf = result.DataAsOf.Time.Format("2006-01-02")
	}
	if result.IngestedAt.Valid {
		meta.IngestedAt = result.IngestedAt.Time.UTC().Format(time.RFC3339)
	}
	return meta
}

func fuelQueryError(ctx context.Context, err error) error {
	if errors.Is(err, model.ErrFuelQueryUnavailable) {
		logx.WithContext(ctx).Errorw("fuel query dependency unavailable", logx.Field("error", err))
		return errorx.ServiceUnavailable(err)
	}
	return err
}
