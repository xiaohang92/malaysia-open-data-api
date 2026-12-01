// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package fuel

import (
	"context"
	"strings"
	"time"

	"github.com/xiaohang92/malaysia-open-data-api/internal/domain"
	"github.com/xiaohang92/malaysia-open-data-api/internal/errorx"
	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
	"github.com/xiaohang92/malaysia-open-data-api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type FuelHistoryLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 燃油价历史
func NewFuelHistoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FuelHistoryLogic {
	return &FuelHistoryLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *FuelHistoryLogic) FuelHistory(req *types.FuelHistoryReq) (resp *types.FuelHistoryResp, err error) {
	if req == nil {
		return nil, errorx.BadRequest(nil)
	}
	fuelCode := strings.TrimSpace(req.Fuel)
	if !domain.IsFuelCode(fuelCode) {
		return nil, errorx.InvalidFuelOrSeries()
	}
	series := req.Series
	if series == "" {
		series = "level"
	}
	if !domain.IsSeriesType(series) {
		return nil, errorx.InvalidFuelOrSeries()
	}
	if req.Page < 1 || req.Page > 10000 || req.PageSize < 1 || req.PageSize > 200 {
		return nil, errorx.BadRequest(nil)
	}
	var from, to *time.Time
	if req.From != "" {
		date, err := domain.ParseDate(req.From)
		if err != nil {
			return nil, errorx.BadRequest(err)
		}
		from = &date
	}
	if req.To != "" {
		date, err := domain.ParseDate(req.To)
		if err != nil {
			return nil, errorx.BadRequest(err)
		}
		to = &date
	}
	if from != nil && to != nil && from.After(*to) {
		return nil, errorx.BadRequest(nil)
	}
	rows, total, err := l.svcCtx.FuelPriceModel.History(l.ctx, fuelCode, series, from, to, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	meta, err := fuelMeta(l.ctx, l.svcCtx)
	if err != nil {
		return nil, err
	}
	items := make([]types.FuelHistoryItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, types.FuelHistoryItem{EffectiveDate: row.EffectiveDate.Format("2006-01-02"), ValueRm: row.ValueRm})
	}
	return &types.FuelHistoryResp{
		Fuel: fuelCode, Series: series, Items: items, Page: req.Page,
		PageSize: req.PageSize, Total: total, Meta: meta,
	}, nil
}
