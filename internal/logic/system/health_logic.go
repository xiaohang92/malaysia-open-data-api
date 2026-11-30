// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package system

import (
	"context"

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
	// todo: add your logic here and delete this line

	return
}
