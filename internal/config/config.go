// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/rest"
)

type Config struct {
	rest.RestConf
	CacheRedis cache.CacheConf
	FuelCache  FuelCacheConfig
	Mysql      MysqlConfig
	Ingest     IngestConfig
}

type MysqlConfig struct {
	DataSource string
}

type IngestConfig struct {
	Enabled         bool
	IntervalMinutes int
	StaleAfterHours int
	Fuelprice       FuelpriceConfig
}

type FuelpriceConfig struct {
	URL            string
	TimeoutSeconds int
	MaxRetries     int
	UserAgent      string
}

type FuelCacheConfig struct {
	ResultTTLSeconds  int `json:",range=[1:]"`
	VersionTTLSeconds int `json:",range=[1:]"`
	HTTPMaxAgeSeconds int `json:",range=[1:]"`
}
