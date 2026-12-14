package httpapi

// ADR-054 D5 的 data 接线判据：追踪包在 Routes() 最外层，入站 traceparent
// 优先。断言「响应头 X-Trace-ID == 入站 traceparent 的 trace_id」同时证明
// 三件事：中间件在链上、提取生效、回写生效 —— 只断言「有个 32 位十六进制」
// 会放过「自己新起一条 trace」这种断链形态。
//
// 探针选 /healthz：它不需要库、不需要装配，任何 checkout 都能跑。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	kitotel "github.com/ruoxizhnya/tellurion-kit/otel"
	"github.com/stretchr/testify/require"
)

const tracingParent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

func TestRoutes_WiresTracing(t *testing.T) {
	shutdown, err := kitotel.Init(context.Background(), kitotel.Config{ServiceName: "data-service"})
	require.NoError(t, err)
	defer func() { _ = shutdown(context.Background()) }()

	h := New(nil, WithAuthorizer(NewOpenAuthorizer())).Routes()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("traceparent", tracingParent)
	req.Header.Set("X-Request-ID", "rid-data-trace-1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	traceID := w.Header().Get(kitotel.TraceIDHeader)
	require.Regexp(t, regexp.MustCompile(`^[0-9a-f]{32}$`), traceID)
	require.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", traceID,
		"入站 traceparent 必须成为本请求的 trace_id（否则链路在这一跳断掉）")
}
