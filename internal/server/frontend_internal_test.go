package server

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/great-magician-01/timeline/internal/platform/accesslog"
	"github.com/great-magician-01/timeline/internal/platform/config"
	"github.com/great-magician-01/timeline/internal/transport/middleware"
	"github.com/great-magician-01/timeline/web"
)

// stubReadiness 是 server.Readiness 的假实现：连接池始终为 nil，只控制迁移标记，
// 用于覆盖 /readyz 的未就绪分支与未知 /api 的 503/404 分支（不需要真实数据库）。
type stubReadiness struct {
	ready      bool
	migrations bool
}

func (s stubReadiness) Ready() bool          { return s.ready }
func (s stubReadiness) Pool() *pgxpool.Pool  { return nil }
func (s stubReadiness) MigrationsDone() bool { return s.migrations }

// discardLogger 返回丢弃输出的测试日志器。
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// newTestContext 构造独立的 Gin 上下文与响应记录器。
func newTestContext(method, target string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(method, target, nil)
	return ctx, recorder
}

// TestIsAPIRequest 校验 /api 前缀判定：只有 api 及其子路径算 API，
// 相似前缀（/apifoo）、清理后越出 api 的路径都不算，避免 SPA 回退吞掉接口。
func TestIsAPIRequest(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/api", true},
		{"/api/", true},
		{"/api/v1", true},
		{"/api/v1/auth/config", true},
		{"api/v1", true},
		{"/", false},
		{"/posts/1", false},
		{"/healthz", false},
		{"/apifoo", false},
		{"/apiary/users", false},
		{"/api/../users", false},
		{"/assets/app.js", false},
	}
	for _, tc := range cases {
		if got := isAPIRequest(tc.path); got != tc.want {
			t.Errorf("isAPIRequest(%q) = %v，期望 %v", tc.path, got, tc.want)
		}
	}
}

// TestServeIndex 校验 SPA 入口读取：存在 index.html 时按 HTML 返回，缺失时 500。
func TestServeIndex(t *testing.T) {
	ctx, recorder := newTestContext(http.MethodGet, "/")
	serveIndex(ctx, fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html>timeline</html>")},
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d，期望 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("Content-Type=%q，期望 text/html", got)
	}
	if body := recorder.Body.String(); body != "<html>timeline</html>" {
		t.Fatalf("index.html 内容不符: %q", body)
	}

	ctx, recorder = newTestContext(http.MethodGet, "/")
	serveIndex(ctx, fstest.MapFS{})
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("缺少 index.html 时 status=%d，期望 500", recorder.Code)
	}
}

// TestNotFoundAPI 校验未知 API 的 JSON 404 形状（错误码与中文提示）。
func TestNotFoundAPI(t *testing.T) {
	ctx, recorder := newTestContext(http.MethodGet, "/api/v1/nope")
	notFoundAPI(ctx)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status=%d，期望 404", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `"not_found"`) || !strings.Contains(body, "接口不存在") {
		t.Fatalf("404 响应形状不符: %s", body)
	}
}

// TestHandleUnknownAPIReadiness 校验未知 /api 路径：未就绪 503、就绪 404、nil 就绪状态按未就绪。
func TestHandleUnknownAPIReadiness(t *testing.T) {
	cases := []struct {
		name      string
		readiness Readiness
		wantCode  int
		wantCode2 string
	}{
		{"nil readiness 视为未就绪", nil, http.StatusServiceUnavailable, "service_unavailable"},
		{"未就绪 503", stubReadiness{}, http.StatusServiceUnavailable, "service_unavailable"},
		{"就绪后 404", stubReadiness{ready: true, migrations: true}, http.StatusNotFound, "not_found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := &Server{readiness: tc.readiness, log: discardLogger()}
			ctx, recorder := newTestContext(http.MethodGet, "/api/v1/nope")
			srv.handleUnknownAPI(ctx)
			if recorder.Code != tc.wantCode {
				t.Fatalf("status=%d，期望 %d，body=%s", recorder.Code, tc.wantCode, recorder.Body.String())
			}
			if !strings.Contains(recorder.Body.String(), tc.wantCode2) {
				t.Fatalf("错误码不符，body=%s", recorder.Body.String())
			}
		})
	}
}

// TestReadyzReportsNotReady 校验 /readyz 未就绪分支：连接池缺失或迁移未完成时 503，
// 并分别报告 database/migrations 状态。
func TestReadyzReportsNotReady(t *testing.T) {
	cases := []struct {
		name      string
		readiness Readiness
		wantDB    string
		wantMigr  string
	}{
		{"nil readiness", nil, "disconnected", "pending"},
		{"未连接未迁移", stubReadiness{}, "disconnected", "pending"},
		{"未连接但迁移完成", stubReadiness{migrations: true}, "disconnected", "done"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := &Server{readiness: tc.readiness, log: discardLogger()}
			ctx, recorder := newTestContext(http.MethodGet, "/readyz")
			srv.handleReadyz(ctx)
			if recorder.Code != http.StatusServiceUnavailable {
				t.Fatalf("status=%d，期望 503", recorder.Code)
			}
			body := recorder.Body.String()
			if !strings.Contains(body, tc.wantDB) || !strings.Contains(body, tc.wantMigr) {
				t.Fatalf("readyz 状态不符: %s", body)
			}
		})
	}
}

// TestBuiltFrontendServesSPAAndAssets 覆盖前端已构建时的托管行为：
// / 与 SPA 路由回退到 index.html，dist 内静态资源按文件返回。
// 未构建（无 index.html）时跳过，由占位页分支覆盖。
func TestBuiltFrontendServesSPAAndAssets(t *testing.T) {
	if _, built := web.Dist(); !built {
		t.Skip("web/dist 未构建（缺少 index.html），本用例只覆盖已构建分支")
	}
	srv := New(&config.Config{LogLevel: "debug"}, discardLogger(), stubReadiness{ready: true}, nil)
	do := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		resp := httptest.NewRecorder()
		srv.Handler().ServeHTTP(resp, req)
		return resp
	}

	for _, path := range []string{"/", "/posts/123", "/users/alice"} {
		resp := do(path)
		if resp.Code != http.StatusOK {
			t.Fatalf("%s status=%d，期望 SPA 回退 200", path, resp.Code)
		}
		if contentType := resp.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/html") {
			t.Fatalf("%s Content-Type=%q，期望 text/html", path, contentType)
		}
	}

	// 已构建产物中的静态文件直接由 dist 提供（favicon 是仓库内固定文件）。
	resp := do("/favicon.svg")
	if resp.Code != http.StatusOK {
		t.Fatalf("/favicon.svg status=%d，期望 200", resp.Code)
	}
	if contentType := resp.Header().Get("Content-Type"); !strings.Contains(contentType, "svg") {
		t.Fatalf("/favicon.svg Content-Type=%q，期望 svg", contentType)
	}
}

// accessLogCaptureSink 记录访问日志中间件投递到独立 IP 访问日志的条目。
type accessLogCaptureSink struct{ entries []accesslog.Entry }

func (s *accessLogCaptureSink) Write(entry accesslog.Entry) error {
	s.entries = append(s.entries, entry)
	return nil
}

// TestIsPageDocument 校验静态托管中的页面文档判定：仅 HTML 计入访问日志。
func TestIsPageDocument(t *testing.T) {
	cases := map[string]bool{
		"index.html":      true,
		"pages/about.htm": true,
		"assets/app.js":   false,
		"favicon.svg":     false,
		"assets/app.css":  false,
	}
	for p, want := range cases {
		if got := isPageDocument(p); got != want {
			t.Errorf("isPageDocument(%q) = %v，期望 %v", p, got, want)
		}
	}
}

// TestServeDistFileSkipsAccessLogForAssets 使用内存 dist 覆盖 serveDistFile：
// 实际提供的非 HTML 静态文件（含不命中中间件路径规则的 /static/logo.png）跳过访问日志，
// HTML 页面文档照常记录。
func TestServeDistFileSkipsAccessLogForAssets(t *testing.T) {
	dist := fstest.MapFS{
		"index.html":      &fstest.MapFile{Data: []byte("<html>ok</html>")},
		"assets/app.js":   &fstest.MapFile{Data: []byte("console.log(1)")},
		"assets/app.css":  &fstest.MapFile{Data: []byte("body{}")},
		"static/logo.png": &fstest.MapFile{Data: []byte("png")},
	}
	cases := []struct {
		filePath   string
		wantType   string
		wantStatus int
		wantLogged bool
	}{
		{"/assets/app.js", "javascript", http.StatusOK, false},
		{"/assets/app.css", "text/css", http.StatusOK, false},
		{"/static/logo.png", "image/png", http.StatusOK, false},
		// net/http 文件服务会把 /index.html 重定向到 ./（无响应体与 Content-Type）；它属于 HTML 页面文档，仍应记录日志。
		{"/index.html", "", http.StatusMovedPermanently, true},
	}
	for _, tc := range cases {
		t.Run(tc.filePath, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, nil))
			engine := gin.New()
			engine.Use(middleware.AccessLog(logger, nil))
			engine.NoRoute(func(c *gin.Context) {
				p := strings.TrimPrefix(path.Clean("/"+c.Request.URL.Path), "/")
				if !serveDistFile(c, dist, p) {
					c.Status(http.StatusNotFound)
				}
			})

			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, tc.filePath, nil))
			if recorder.Code != tc.wantStatus {
				t.Fatalf("status=%d，期望 %d", recorder.Code, tc.wantStatus)
			}
			if tc.wantType != "" {
				if got := recorder.Header().Get("Content-Type"); !strings.Contains(got, tc.wantType) {
					t.Fatalf("Content-Type=%q，期望包含 %q", got, tc.wantType)
				}
			}
			if logged := strings.TrimSpace(buf.String()) != ""; logged != tc.wantLogged {
				t.Fatalf("logged=%v，期望 %v，日志=%s", logged, tc.wantLogged, buf.String())
			}
		})
	}
}

// TestBuiltFrontendAccessLogExcludesStaticAssets 覆盖已构建前端的真实静态产物：
// /assets/*.js|css、/favicon.svg 与缺失的过期 /assets/*.js（回退 index.html）不写访问日志；
// 页面（/、SPA 路由、带点号标签路由、/index.html）与 /api 接口照常写入应用日志与独立 IP 访问日志。
func TestBuiltFrontendAccessLogExcludesStaticAssets(t *testing.T) {
	dist, built := web.Dist()
	if !built {
		t.Skip("web/dist 未构建（缺少 index.html），本用例只覆盖已构建分支")
	}
	jsPath, cssPath := "", ""
	_ = fs.WalkDir(dist, "assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		switch strings.ToLower(path.Ext(p)) {
		case ".js":
			if jsPath == "" {
				jsPath = "/" + p
			}
		case ".css":
			if cssPath == "" {
				cssPath = "/" + p
			}
		}
		return nil
	})
	if jsPath == "" || cssPath == "" {
		t.Skipf("web/dist 未包含 JS/CSS 构建产物: js=%q css=%q", jsPath, cssPath)
	}

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	sink := &accessLogCaptureSink{}
	srv := New(&config.Config{LogLevel: "info"}, logger, stubReadiness{ready: true, migrations: true}, sink)
	do := func(p string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		resp := httptest.NewRecorder()
		srv.Handler().ServeHTTP(resp, req)
		return resp
	}
	reset := func() {
		buf.Reset()
		sink.entries = nil
	}

	for _, staticPath := range []string{jsPath, cssPath, "/favicon.svg", "/assets/missing-old.js"} {
		reset()
		resp := do(staticPath)
		if resp.Code != http.StatusOK {
			t.Fatalf("%s status=%d，期望 200", staticPath, resp.Code)
		}
		if strings.TrimSpace(buf.String()) != "" || len(sink.entries) != 0 {
			t.Fatalf("%s 为静态资源，不应写访问日志: log=%s entries=%#v", staticPath, buf.String(), sink.entries)
		}
	}

	loggedPaths := []struct {
		path       string
		wantStatus int
	}{
		{"/", http.StatusOK},
		{"/posts/1", http.StatusOK},
		{"/tags/node.js", http.StatusOK},
		// /index.html 由文件服务重定向到 ./（301），仍属于页面文档，照常记录。
		{"/index.html", http.StatusMovedPermanently},
		{"/api/v1/not-exists", http.StatusNotFound},
	}
	for _, tc := range loggedPaths {
		reset()
		resp := do(tc.path)
		if resp.Code != tc.wantStatus {
			t.Fatalf("%s status=%d，期望 %d", tc.path, resp.Code, tc.wantStatus)
		}
		if len(sink.entries) != 1 || sink.entries[0].Path != tc.path {
			t.Fatalf("%s 应写入 1 条独立 IP 访问日志，实际 %#v", tc.path, sink.entries)
		}
		var entry map[string]any
		if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
			t.Fatalf("%s 应用访问日志不是合法 JSON: %v body=%s", tc.path, err, buf.String())
		}
		if entry["path"] != tc.path || entry["msg"] != "http" {
			t.Fatalf("%s 应用访问日志内容不符: %#v", tc.path, entry)
		}
	}
}
