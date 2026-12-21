package middleware

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	"github.com/skytt/cyberecho/server/biz/response"
	"github.com/skytt/cyberecho/server/internal/repository"
)

func ActiveCar(repo *repository.Repo) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		uid := UserID(c)
		if uid == 0 {
			response.Error(c, consts.StatusUnauthorized, "未认证")
			c.Abort()
			return
		}

		uc, err := repo.GetActiveUserCar(ctx, uid)
		if err != nil {
			response.Error(c, consts.StatusBadRequest, "请先选择一辆车")
			c.Abort()
			return
		}

		c.Set(KeyCarID, uc.CarID)
		c.Next(ctx)
	}
}
