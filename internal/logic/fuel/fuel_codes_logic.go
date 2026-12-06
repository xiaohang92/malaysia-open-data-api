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
}

// 油品代码目录
func NewFuelCodesLogic(ctx context.Context, _ *svc.ServiceContext) *FuelCodesLogic {
	return &FuelCodesLogic{
		Logger: logx.WithContext(ctx),
	}
}

func (l *FuelCodesLogic) FuelCodes() (resp *types.FuelCodesResp, err error) {
	items := domain.FuelCodes()
	resp = &types.FuelCodesResp{
		Items: make([]types.FuelCode, 0, len(items)),
		Meta:  types.FuelCodesMeta{Source: fuelpriceSource, License: fuelpriceLicense},
	}
	for _, item := range items {
		resp.Items = append(resp.Items, types.FuelCode{
			Code: item.Code, Label: item.Label, Unit: "RM/litre",
			AvailableFrom: item.AvailableFrom, Note: item.Note,
		})
	}
	return resp, nil
}
