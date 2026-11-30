// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package system

import (
	"context"
	"errors"
	"time"

	"github.com/xiaohang92/malaysia-open-data-api/internal/domain"
	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
	"github.com/xiaohang92/malaysia-open-data-api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type HealthLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 服务与数据新鲜度
func NewHealthLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HealthLogic {
	return &HealthLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *HealthLogic) Health() (resp *types.HealthResp, err error) {
	var fuelCodes []string
	for _, fuel := range domain.FuelCodes() {
		fuelCodes = append(fuelCodes, fuel.Code)
	}
	var latestDate time.Time
	lookupFailed := false
	for _, series := range []string{"level", "change_weekly"} {
		date, err := l.svcCtx.FuelPriceModel.LatestDate(l.ctx, series, fuelCodes)
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				continue
			}
			l.Errorw("health could not read latest fuel price date", logx.Field("error", err))
			lookupFailed = true
			continue
		}
		if latestDate.IsZero() || date.After(latestDate) {
			latestDate = date
		}
	}
	lastRun, err := l.svcCtx.IngestRunModel.LatestForDataset(l.ctx, "fuelprice")
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		l.Errorw("health could not read latest ingest run", logx.Field("error", err))
		lookupFailed = true
	}
	lastSuccess, err := l.svcCtx.IngestRunModel.LatestSuccessfulForDataset(l.ctx, "fuelprice")
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		l.Errorw("health could not read latest successful ingest run", logx.Field("error", err))
		lookupFailed = true
	}
	item := types.DatasetHealth{ID: "fuelprice"}
	if !latestDate.IsZero() {
		item.DataAsOf = latestDate.Format("2006-01-02")
	}
	if lastRun != nil {
		item.LastRunStatus = lastRun.Status
	}
	item.Stale = lookupFailed || lastSuccess == nil || time.Since(lastSuccess.FinishedAt.UTC()) > time.Duration(l.svcCtx.Config.Ingest.StaleAfterHours)*time.Hour
	if lastSuccess != nil {
		item.IngestedAt = lastSuccess.FinishedAt.UTC().Format(time.RFC3339)
	}
	status := "ok"
	if item.Stale {
		status = "degraded"
	}
	return &types.HealthResp{Status: status, Datasets: []types.DatasetHealth{item}}, nil
}
