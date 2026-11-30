// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package fuel

import (
	"context"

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
	// todo: add your logic here and delete this line

	return
}
