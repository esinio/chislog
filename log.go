package chislog

import (
	"context"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

type RequestIDLoggerHandler struct {
	slog.Handler
}

/*
handler := NewRequestIDLoggerHandler()
logger := slog.New(handler)
slog.SetDefault(logger)

r := chi.NewRouter()
// 3. 注册标准中间件
r.Use(middleware.RequestID) // 为每个请求生成唯一 ID
r.Use(middleware.RealIP)
r.Use(Recoverer)        // 自定义 Panic 恢复
r.Use(mytrace.TracingMiddleware) // 自定义 otel trace handler
r.Use(StructuredLogger) // 自定义 slog 中间件
*/
func NewRequestIDLoggerHandler(h slog.Handler) slog.Handler {
	return &RequestIDLoggerHandler{h}
}

func (h RequestIDLoggerHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := middleware.GetReqID(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

// ✨ 修复核心：重写 WithAttrs，确保 With 之后外壳依然是 RequestIDLoggerHandler
func (h RequestIDLoggerHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return RequestIDLoggerHandler{Handler: h.Handler.WithAttrs(attrs)}
}

// ✨ 修复核心：重写 WithGroup，确保 Group 之后外壳依然是 RequestIDLoggerHandler
func (h RequestIDLoggerHandler) WithGroup(name string) slog.Handler {
	return RequestIDLoggerHandler{Handler: h.Handler.WithGroup(name)}
}

// StructuredLogger：升级版中间件，利用 slog 官方的 Group 功能归类日志
func StructuredLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()

		defer func() {
			// ✨ 使用 InfoContext，让这次请求的总日志也带上 request_id
			slog.InfoContext(r.Context(), "HTTP请求结束",
				slog.Group("req",
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
				),
				slog.Group("resp",
					slog.Int("status", ww.Status()),
					slog.Int("bytes", ww.BytesWritten()),
					slog.Duration("latency", time.Since(start)),
				),
				slog.Group("client",
					// ✨ 修复：r.RemoteAddr 会带端口且无视代理。r.Context() 已被 RealIP 中间件改写，或者直接取 r.Header
					slog.String("ip", r.RemoteAddr),
					slog.String("ua", r.Header.Get("User-Agent")),
				),
			)
		}()

		next.ServeHTTP(ww, r)
	})
}

// Recoverer 捕获 Panic 并利用全局默认的 slog 记录结构化日志
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rvr := recover(); rvr != nil {
				// ✨ 出错时用 ErrorContext 依然能追踪到是哪个请求崩溃了！
				slog.ErrorContext(r.Context(), "检测到 Panic 崩溃",
					slog.Any("error", rvr),
					slog.String("stack", string(debug.Stack())),
				)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
