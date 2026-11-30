// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package fuel

import (
	"context"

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
	// todo: add your logic here and delete this line

	return
}
