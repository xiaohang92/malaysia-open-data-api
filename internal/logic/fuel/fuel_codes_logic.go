// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package fuel

import (
	"context"

	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
	"github.com/xiaohang92/malaysia-open-data-api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type FuelCodesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 油品代码目录
func NewFuelCodesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FuelCodesLogic {
	return &FuelCodesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *FuelCodesLogic) FuelCodes() (resp *types.FuelCodesResp, err error) {
	// todo: add your logic here and delete this line

	return
}
