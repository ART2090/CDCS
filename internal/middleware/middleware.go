package middleware

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"

	"CDCS/internal/model"
	"CDCS/internal/store"
)

type ctxKey int

const (
	CtxUser ctxKey = iota
	CtxIP
)

func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return host
}

func UserFrom(ctx context.Context) *model.User {
	u, _ := ctx.Value(CtxUser).(*model.User)
	return u
}

func IPFrom(ctx context.Context) string {
	ip, _ := ctx.Value(CtxIP).(string)
	return ip
}

// AuthMiddleware requires a valid session cookie.
func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("dcds_session")
		if err != nil || c.Value == "" {
			WriteErr(w, http.StatusUnauthorized, "未登录")
			return
		}
		u, err := store.GetSessionUser(c.Value)
		if err != nil {
			WriteErr(w, http.StatusUnauthorized, "登录已失效，请重新登录")
			return
		}
		ctx := context.WithValue(r.Context(), CtxUser, u)
		ctx = context.WithValue(ctx, CtxIP, ClientIP(r))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// IsLoopback reports whether ip is a loopback address (127.0.0.1 / ::1).
// 本机回环地址始终豁免白名单严格模式，保证本机/服务器自身访问不受影响。
func IsLoopback(ip string) bool {
	return ip == "127.0.0.1" || ip == "::1"
}

// WhitelistMiddleware enforces strict-mode IP whitelist.
// Rules:
//   - mode ON: every request must come from a whitelisted IP.
//   - 本机回环地址 (127.0.0.1 / ::1) 始终放行。
//   - /api/auth/login additionally requires the IP to be bound to the logging-in user
//     (checked inside the handler, since credentials aren't known here).
//   - authenticated admin sessions are exempt.
//   - /api/auth/register requires the IP to be whitelisted but unbound (checked in handler).
func WhitelistMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !store.WhitelistModeEnabled() {
			next.ServeHTTP(w, r)
			return
		}
		ip := ClientIP(r)
		if IsLoopback(ip) {
			next.ServeHTTP(w, r)
			return
		}
		ok, err := store.WhitelistContainsIP(ip)
		if err != nil {
			WriteErr(w, http.StatusInternalServerError, "白名单检查失败")
			return
		}
		if ok {
			next.ServeHTTP(w, r)
			return
		}
		// admin session exemption
		if c, err := r.Cookie("dcds_session"); err == nil && c.Value != "" {
			if u, err := store.GetSessionUser(c.Value); err == nil && u.Role == model.RoleAdmin {
				next.ServeHTTP(w, r)
				return
			}
		}
		WriteErr(w, http.StatusForbidden, "当前IP不在访问白名单中，请联系管理员添加")
	})
}

// AdminMiddleware requires the authenticated user to be an admin.
func AdminMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := UserFrom(r.Context())
		if u == nil || u.Role != model.RoleAdmin {
			WriteErr(w, http.StatusForbidden, "无管理员权限")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---------- 登录/注册页面网段限制 ----------

// 是否允许访问登录/注册页面（及其 API）：
//   - 本机回环地址 (127.0.0.1 / ::1) 始终放行（防锁死保险，不依赖数据库）；
//   - 其余 IP 按「IP段管理」中配置的网段判定（管理员后台可增删，立即生效）。
func IPAllowedForAuthPages(ip string) bool {
	if IsLoopback(ip) {
		return true
	}
	return store.SegmentAllowsIP(ip)
}

// AuthGateMiddleware 限制登录/注册相关接口仅允许指定网段访问。
func AuthGateMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !IPAllowedForAuthPages(ClientIP(r)) {
			WriteErr(w, http.StatusForbidden, "当前IP网段不允许访问登录/注册页面")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// WriteJSON writes a standard JSON envelope.
func WriteJSON(w http.ResponseWriter, code int, ok bool, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if ok {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": payload})
	} else {
		msg, _ := payload.(string)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": msg})
	}
}

func WriteErr(w http.ResponseWriter, code int, msg string) {
	WriteJSON(w, code, false, msg)
}

func ReadJSON(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

// RejectBareString sanitizes empty strings to "" handled by callers.
func Clean(s string) string { return strings.TrimSpace(s) }
