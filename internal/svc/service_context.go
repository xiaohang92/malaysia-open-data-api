// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package svc

import (
	"github.com/xiaohang92/malaysia-open-data-api/internal/config"
	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type ServiceContext struct {
	Config         config.Config
	FuelPriceModel model.FuelPriceModel
	IngestRunModel model.IngestRunModel
}

func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.Mysql.DataSource)
	return &ServiceContext{
		Config:         c,
		FuelPriceModel: model.NewFuelPriceModel(conn),
		IngestRunModel: model.NewIngestRunModel(conn),
	}
}
