// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package system

import (
	"net/http"

	"github.com/xiaohang92/malaysia-open-data-api/internal/logic/system"
	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 服务与数据新鲜度
func HealthHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := system.NewHealthLogic(r.Context(), svcCtx)
		resp, err := l.Health()
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
