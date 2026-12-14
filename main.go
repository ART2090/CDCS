package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"CDCS/internal/db"
	"CDCS/internal/handler"
	"CDCS/internal/middleware"
)

func main() {
	addr := flag.String("addr", "0.0.0.0:8080", "监听地址")
	dataDir := flag.String("data", "data", "数据目录")
	flag.Parse()

	if err := db.Init(*dataDir); err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}

	staticDir, err := filepath.Abs("static")
	if err != nil {
		log.Fatal(err)
	}
	if _, err := os.Stat(staticDir); err != nil {
		log.Fatalf("未找到前端目录: %s", staticDir)
	}

	mux := http.NewServeMux()

	// ---------- auth (public, but whitelist-gated) ----------
	mux.Handle("POST /api/auth/register", middleware.AuthGateMiddleware(http.HandlerFunc(handler.HandleRegister)))
	mux.Handle("POST /api/auth/login", middleware.AuthGateMiddleware(http.HandlerFunc(handler.HandleLogin)))
	mux.HandleFunc("POST /api/auth/logout", handler.HandleLogout)
	mux.HandleFunc("GET /api/auth/me", handler.HandleMe)
	mux.Handle("GET /api/myip", middleware.AuthGateMiddleware(http.HandlerFunc(handler.HandleMyIP)))

	// ---------- user doc APIs (auth required) ----------
	mux.Handle("GET /api/todos", middleware.AuthMiddleware(http.HandlerFunc(handler.HandleTodos)))
	mux.Handle("GET /api/docs", middleware.AuthMiddleware(http.HandlerFunc(handler.HandleMyDocs)))
	mux.Handle("GET /api/docs/{id}", middleware.AuthMiddleware(http.HandlerFunc(handler.HandleDocDetail)))
	mux.Handle("GET /api/history", middleware.AuthMiddleware(http.HandlerFunc(handler.HandleHistory)))
	mux.Handle("POST /api/todos/batch-receive", middleware.AuthMiddleware(http.HandlerFunc(handler.HandleBatchReceive)))
	mux.Handle("POST /api/todos/batch-reject", middleware.AuthMiddleware(http.HandlerFunc(handler.HandleBatchReject)))
	mux.Handle("POST /api/docs/batch-transfer", middleware.AuthMiddleware(http.HandlerFunc(handler.HandleBatchTransfer)))
	mux.Handle("POST /api/docs", middleware.AuthMiddleware(http.HandlerFunc(handler.HandleRegisterDoc)))
	mux.Handle("GET /api/units", middleware.AuthMiddleware(http.HandlerFunc(handler.HandleUnitsList)))
	mux.Handle("GET /api/users", middleware.AuthMiddleware(http.HandlerFunc(handler.HandleUserList)))

	// ---------- admin APIs (auth + admin) ----------
	admin := func(h http.HandlerFunc) http.Handler {
		return middleware.AuthMiddleware(middleware.AdminMiddleware(http.HandlerFunc(h)))
	}
	mux.Handle("GET /api/admin/whitelist", admin(handler.HandleWhitelistList))
	mux.Handle("GET /api/admin/whitelist/mode", admin(handler.HandleWhitelistMode))
	mux.Handle("PUT /api/admin/whitelist/mode", admin(handler.HandleWhitelistSetMode))
	mux.Handle("POST /api/admin/whitelist", admin(handler.HandleWhitelistAdd))
	mux.Handle("PUT /api/admin/whitelist/{id}", admin(handler.HandleWhitelistUpdate))
	mux.Handle("DELETE /api/admin/whitelist/{id}", admin(handler.HandleWhitelistDelete))
	mux.Handle("GET /api/admin/users", admin(handler.HandleAdminUsers))
	mux.Handle("PUT /api/admin/users/{id}", admin(handler.HandleUserUpdate))
	mux.Handle("POST /api/admin/transfer-admin", admin(handler.HandleTransferAdmin))
	mux.Handle("GET /api/admin/flow", admin(handler.HandleFlowOverview))
	mux.Handle("POST /api/admin/batch-archive", admin(handler.HandleBatchArchive))
	mux.Handle("GET /api/admin/archives", admin(handler.HandleArchivesList))
	mux.Handle("GET /api/admin/archives/{id}", admin(handler.HandleArchiveDetail))
	mux.Handle("POST /api/admin/archives/{id}/complete", admin(handler.HandleArchiveComplete))
	mux.Handle("POST /api/admin/archives/{id}/revoke", admin(handler.HandleArchiveRevoke))
	mux.Handle("GET /api/admin/units", admin(handler.HandleUnitsList))
	mux.Handle("POST /api/admin/units", admin(handler.HandleUnitsAdd))
	mux.Handle("PUT /api/admin/units/{id}", admin(handler.HandleUnitsUpdate))
	mux.Handle("DELETE /api/admin/units/{id}", admin(handler.HandleUnitsDelete))
	mux.Handle("GET /api/admin/segments", admin(handler.HandleSegmentsList))
	mux.Handle("POST /api/admin/segments", admin(handler.HandleSegmentsAdd))
	mux.Handle("DELETE /api/admin/segments/{id}", admin(handler.HandleSegmentsDelete))
	mux.Handle("GET /api/admin/audit", admin(handler.HandleAuditList))

	// ---------- static ----------
	fs := http.FileServer(http.Dir(staticDir))
	mux.Handle("GET /static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 登录/注册页面仅限指定网段可见
		if strings.TrimPrefix(r.URL.Path, "/static/") == "login.html" && !middleware.IPAllowedForAuthPages(middleware.ClientIP(r)) {
			http.Error(w, "当前IP网段不允许访问登录/注册页面", http.StatusForbidden)
			return
		}
		http.StripPrefix("/static/", fs).ServeHTTP(w, r)
	}))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		// 根路径跳登录页，由登录页门控决定是否可访问
		http.Redirect(w, r, "/static/login.html", http.StatusFound)
	})
	mux.Handle("GET /{page}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// serve static files (main.html, admin.html, print_archive.html, css, js)
		name := r.PathValue("page")
		if name == "" {
			http.Redirect(w, r, "/static/login.html", http.StatusFound)
			return
		}
		// 登录/注册页面仅限指定网段可见
		if name == "login.html" && !middleware.IPAllowedForAuthPages(middleware.ClientIP(r)) {
			http.Error(w, "当前IP网段不允许访问登录/注册页面", http.StatusForbidden)
			return
		}
		fs.ServeHTTP(w, r)
	}))

	handler := middleware.WhitelistMiddleware(mux)

	fmt.Printf("密级文件流转系统已启动: http://%s\n", *addr)
	fmt.Printf("静态目录: %s  数据目录: %s\n", staticDir, *dataDir)
	fmt.Println("首次访问请注册账号，第一个注册用户自动成为管理员。")
	log.Fatal(http.ListenAndServe(*addr, handler))
}
