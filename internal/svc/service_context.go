// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package svc

import (
	"github.com/xiaohang92/malaysia-open-data-api/internal/config"
)

type ServiceContext struct {
	Config config.Config
}

func NewServiceContext(c config.Config) *ServiceContext {
	return &ServiceContext{
		Config: c,
	}
}
