// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package fuel

import (
	"context"
	"errors"
	"strings"

	"github.com/xiaohang92/malaysia-open-data-api/internal/domain"
	"github.com/xiaohang92/malaysia-open-data-api/internal/errorx"
	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
	"github.com/xiaohang92/malaysia-open-data-api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type FuelLatestLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 最新燃油价
func NewFuelLatestLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FuelLatestLogic {
	return &FuelLatestLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *FuelLatestLogic) FuelLatest(req *types.FuelLatestReq) (resp *types.FuelLatestResp, err error) {
	if req == nil {
		return nil, errorx.BadRequest(nil)
	}
	series := req.Series
	if series == "" {
		series = "level"
	}
	if !domain.IsSeriesType(series) {
		return nil, errorx.InvalidFuelOrSeries()
	}
	fuelCodes, err := requestedFuelCodes(req.Fuel)
	if err != nil {
		return nil, err
	}
	date, err := l.svcCtx.FuelPriceModel.LatestDate(l.ctx, series, fuelCodes)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errorx.FuelDataNotFound()
		}
		return nil, err
	}
	rows, err := l.svcCtx.FuelPriceModel.ListByDate(l.ctx, date, series, fuelCodes)
	if err != nil {
		return nil, err
	}
	pricesByCode := make(map[string]float64, len(rows))
	for _, row := range rows {
		pricesByCode[row.FuelCode] = row.ValueRm
	}
	prices := make([]types.FuelPrice, 0, len(rows))
	for _, code := range fuelCodes {
		if value, ok := pricesByCode[code]; ok {
			prices = append(prices, types.FuelPrice{Fuel: code, ValueRm: value})
		}
	}
	meta, err := fuelMeta(l.ctx, l.svcCtx)
	if err != nil {
		return nil, err
	}
	return &types.FuelLatestResp{EffectiveDate: date.Format("2006-01-02"), Series: series, Prices: prices, Meta: meta}, nil
}

func requestedFuelCodes(value string) ([]string, error) {
	all := domain.FuelCodes()
	if value == "" {
		codes := make([]string, 0, len(all))
		for _, item := range all {
			codes = append(codes, item.Code)
		}
		return codes, nil
	}
	requested := make(map[string]struct{})
	for _, raw := range strings.Split(value, ",") {
		code := strings.TrimSpace(raw)
		if !domain.IsFuelCode(code) {
			return nil, errorx.InvalidFuelOrSeries()
		}
		requested[code] = struct{}{}
	}
	codes := make([]string, 0, len(requested))
	for _, item := range all {
		if _, ok := requested[item.Code]; ok {
			codes = append(codes, item.Code)
		}
	}
	return codes, nil
}
