package response

import (
	"log/slog"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

type Body struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

func OK(c *app.RequestContext, data interface{}) {
	c.JSON(consts.StatusOK, &Body{
		Code:    0,
		Message: "ok",
		Data:    data,
	})
}

func Created(c *app.RequestContext, data interface{}) {
	c.JSON(consts.StatusCreated, &Body{
		Code:    0,
		Message: "ok",
		Data:    data,
	})
}

// Error responds with an error JSON body. For 5xx status codes the
// call is automatically logged. Pass the underlying error (optional)
// so it appears in the log entry.
func Error(c *app.RequestContext, httpCode int, message string, errs ...error) {
	if httpCode >= 500 {
		attrs := []any{
			"method", string(c.Method()),
			"path", string(c.Path()),
			"status", httpCode,
			"message", message,
		}
		if len(errs) > 0 && errs[0] != nil {
			attrs = append(attrs, "error", errs[0])
		}
		slog.Error("request failed", attrs...)
	}
	c.JSON(httpCode, &Body{
		Code:    httpCode,
		Message: message,
	})
}
