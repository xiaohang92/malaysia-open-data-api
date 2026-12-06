// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package fuel

import (
	"net/http"

	"github.com/xiaohang92/malaysia-open-data-api/internal/errorx"
	"github.com/xiaohang92/malaysia-open-data-api/internal/logic/fuel"
	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
	"github.com/xiaohang92/malaysia-open-data-api/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 最新燃油价
func FuelLatestHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FuelLatestReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, errorx.BadRequest(err))
			return
		}

		l := fuel.NewFuelLatestLogic(r.Context(), svcCtx)
		resp, err := l.FuelLatest(&req)
		if err != nil {
			writeFuelError(w, r, err)
			return
		}
		writeFuelResponse(w, r, resp, svcCtx.Config.FuelCache.HTTPMaxAgeSeconds)
	}
}
