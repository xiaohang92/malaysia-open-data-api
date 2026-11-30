// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package fuel

import (
	"net/http"

	"github.com/xiaohang92/malaysia-open-data-api/internal/logic/fuel"
	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 油品代码目录
func FuelCodesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := fuel.NewFuelCodesLogic(r.Context(), svcCtx)
		resp, err := l.FuelCodes()
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
