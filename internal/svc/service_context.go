// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package svc

import (
	"context"
	"time"

	"github.com/xiaohang92/malaysia-open-data-api/internal/config"
	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type FuelPriceModel interface {
	LatestDate(context.Context, string, []string) (time.Time, error)
	ListByDate(context.Context, time.Time, string, []string) ([]model.FuelPrice, error)
	History(context.Context, string, string, *time.Time, *time.Time, int, int) ([]model.FuelPrice, int64, error)
	ListAllForDataset(context.Context) ([]model.FuelPrice, error)
	ApplyIngest(context.Context, []model.FuelPrice, *model.IngestRun) error
}

type FuelQueryModel interface {
	LatestResult(context.Context, string, []string) (model.FuelQueryResult, error)
	HistoryResult(context.Context, string, string, *time.Time, *time.Time, int, int) (model.FuelQueryResult, error)
}

type IngestRunModel interface {
	LatestForDataset(context.Context, string) (*model.IngestRun, error)
	LatestSuccessfulForDataset(context.Context, string) (*model.IngestRun, error)
}

type ServiceContext struct {
	Config         config.Config
	FuelPriceModel FuelPriceModel
	FuelQueryModel FuelQueryModel
	IngestRunModel IngestRunModel
}

func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.Mysql.DataSource)
	prices := model.NewFuelPriceModel(conn, c.CacheRedis, c.FuelCache.VersionTTLSeconds, time.Duration(c.FuelCache.ResultTTLSeconds)*time.Second)
	return &ServiceContext{
		Config:         c,
		FuelPriceModel: prices,
		FuelQueryModel: prices,
		IngestRunModel: model.NewIngestRunModel(conn, c.CacheRedis),
	}
}
