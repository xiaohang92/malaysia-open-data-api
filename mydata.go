// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package main

import (
	"flag"
	"time"

	"github.com/xiaohang92/malaysia-open-data-api/internal/config"
	"github.com/xiaohang92/malaysia-open-data-api/internal/errorx"
	"github.com/xiaohang92/malaysia-open-data-api/internal/handler"
	"github.com/xiaohang92/malaysia-open-data-api/internal/ingest"
	"github.com/xiaohang92/malaysia-open-data-api/internal/ingest/fuelprice"
	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/httpx"
)

var configFile = flag.String("f", "etc/mydata-api.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	httpx.SetErrorHandlerCtx(errorx.Handler)

	server := rest.MustNewServer(c.RestConf)
	ctx := svc.NewServiceContext(c)
	handler.RegisterHandlers(server, ctx)

	group := service.NewServiceGroup()
	group.Add(server)
	if c.Ingest.Enabled {
		ingestor := fuelprice.NewIngestor(c.Ingest.Fuelprice, ctx.FuelPriceModel, ctx.IngestRunModel)
		runner, err := ingest.NewRunner(ingestor, time.Duration(c.Ingest.IntervalMinutes)*time.Minute)
		logx.Must(err)
		group.Add(runner)
	}
	logx.Infof("Starting server at %s:%d...", c.Host, c.Port)
	defer group.Stop()
	group.Start()
}
