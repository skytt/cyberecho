package auth

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	"github.com/skytt/cyberecho/server/biz/deps"
)

func TeslaFleetPublicKey(_ context.Context, c *app.RequestContext) {
	pemBytes, err := deps.AuthSvc.FleetPublicKeyPEM()
	if err != nil {
		c.String(consts.StatusNotFound, err.Error())
		return
	}
	c.Header("Content-Type", "application/x-pem-file")
	c.Header("Cache-Control", "public, max-age=300")
	c.Data(consts.StatusOK, "application/x-pem-file", pemBytes)
}
