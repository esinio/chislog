# chi slog

```go
	r := chi.NewRouter()
	r.Use(middleware.RequestID)                   // 为每个请求生成唯一 ID
	r.Use(middleware.RealIP)                      // RealIP
	r.Use(Recoverer)                              // 自定义 Panic 恢复
	r.Use(telemetry.NewMiddleware("http-server")) // 自定义 otel trace handler
	r.Use(StructuredLogger)                       // 自定义 slog 中间件
```
