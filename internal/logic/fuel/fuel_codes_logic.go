// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package fuel

import (
	"context"

	"github.com/xiaohang92/malaysia-open-data-api/internal/domain"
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
	meta, err := fuelMeta(l.ctx, l.svcCtx)
	if err != nil {
		return nil, err
	}
	items := domain.FuelCodes()
	resp = &types.FuelCodesResp{Items: make([]types.FuelCode, 0, len(items)), Meta: meta}
	for _, item := range items {
		resp.Items = append(resp.Items, types.FuelCode{
			Code: item.Code, Label: item.Label, Unit: "RM/litre",
			AvailableFrom: item.AvailableFrom, Note: item.Note,
		})
	}
	return resp, nil
}
