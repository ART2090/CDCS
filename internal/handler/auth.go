package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"time"

	"CDCS/internal/middleware"
	"CDCS/internal/model"
	"CDCS/internal/store"

	"golang.org/x/crypto/bcrypt"
)

const sessionTTL = 7 * 24 * time.Hour

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

type registerReq struct {
	Password string `json:"password"`
	RealName string `json:"real_name"`
}

func HandleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := middleware.ReadJSON(r, &req); err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	req.RealName = middleware.Clean(req.RealName)
	if len(req.Password) < 6 {
		middleware.WriteErr(w, http.StatusBadRequest, "密码长度至少6位")
		return
	}
	if req.RealName == "" {
		middleware.WriteErr(w, http.StatusBadRequest, "请填写真实姓名")
		return
	}
	// 用户名 = 客户端IP（自动检测，不可修改）
	username := middleware.ClientIP(r)
	if net.ParseIP(username) == nil {
		middleware.WriteErr(w, http.StatusBadRequest, "无法识别您的IP地址")
		return
	}
	ip := username

	// whitelist handling in strict mode（本机回环地址豁免）
	if store.WhitelistModeEnabled() && !middleware.IsLoopback(ip) {
		ok, err := store.WhitelistContainsIP(ip)
		if err != nil {
			middleware.WriteErr(w, http.StatusInternalServerError, "白名单检查失败")
			return
		}
		if !ok {
			middleware.WriteErr(w, http.StatusForbidden, "当前IP不在访问白名单中，请联系管理员先添加IP")
			return
		}
		bound, err := store.WhitelistUserByIP(ip)
		if err != nil {
			middleware.WriteErr(w, http.StatusInternalServerError, "白名单检查失败")
			return
		}
		if bound != nil {
			u, _ := store.GetUserByID(*bound)
			name := ""
			if u != nil {
				name = u.Username
			}
			middleware.WriteErr(w, http.StatusForbidden, "该IP已绑定用户["+name+"]，无法重复注册")
			return
		}
	}

	// first user becomes admin
	n, err := store.CountUsers()
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "数据库错误")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "服务器错误")
		return
	}
	u, err := store.CreateUser(username, string(hash), req.RealName, n == 0)
	if err != nil {
		if err == store.ErrAlreadyExists {
			middleware.WriteErr(w, http.StatusConflict, "该IP已注册过账号，请直接登录")
			return
		}
		middleware.WriteErr(w, http.StatusInternalServerError, "注册失败")
		return
	}
	// auto-bind whitelist entry if present (new user's IP → user)
	_ = store.BindWhitelistByIP(ip, u.ID)

	// create session immediately
	token, _ := newToken()
	if token != "" {
		_ = store.CreateSession(token, u.ID, ip, sessionTTL)
		http.SetCookie(w, &http.Cookie{
			Name: "dcds_session", Value: token, Path: "/",
			HttpOnly: true, SameSite: http.SameSiteLaxMode,
			MaxAge: int(sessionTTL.Seconds()),
		})
	}
	role := model.RoleUser
	if n == 0 {
		role = model.RoleAdmin
	}
	_ = store.AddAudit(u.ID, "register", "注册账号 "+u.Username+"（首个账号自动成为管理员）", ip)
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{
		"user":           u,
		"first_admin":    n == 0,
		"role":           role,
		"whitelist_mode": store.WhitelistModeEnabled(),
	})
}

type loginReq struct {
	Password string `json:"password"`
}

func HandleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := middleware.ReadJSON(r, &req); err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	// 用户名 = 客户端IP（自动检测，用户只需输入密码）
	username := middleware.ClientIP(r)
	if net.ParseIP(username) == nil {
		middleware.WriteErr(w, http.StatusBadRequest, "无法识别您的IP地址")
		return
	}
	u, err := store.GetUserByUsername(username)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		if err == store.ErrNotFound {
			middleware.WriteErr(w, http.StatusUnauthorized, "当前IP("+username+")未注册账号，请先注册或联系管理员")
			return
		}
		middleware.WriteErr(w, http.StatusUnauthorized, "密码错误")
		return
	}
	ip := username
	if store.WhitelistModeEnabled() && !middleware.IsLoopback(ip) {
		ok, err := store.WhitelistContainsIP(ip)
		if err != nil {
			middleware.WriteErr(w, http.StatusInternalServerError, "白名单检查失败")
			return
		}
		if !ok {
			middleware.WriteErr(w, http.StatusForbidden, "当前IP不在访问白名单中")
			return
		}
		bound, err := store.WhitelistUserByIP(ip)
		if err != nil {
			middleware.WriteErr(w, http.StatusInternalServerError, "白名单检查失败")
			return
		}
		if bound == nil || *bound != u.ID {
			middleware.WriteErr(w, http.StatusForbidden, "该IP未绑定到您的账号，请联系管理员绑定（当前绑定: 无）")
			return
		}
	}
	token, err := newToken()
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "服务器错误")
		return
	}
	if err := store.CreateSession(token, u.ID, ip, sessionTTL); err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "服务器错误")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: "dcds_session", Value: token, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		MaxAge: int(sessionTTL.Seconds()),
	})
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{
		"user":           u,
		"whitelist_mode": store.WhitelistModeEnabled(),
	})
}

func HandleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("dcds_session"); err == nil {
		_ = store.DeleteSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: "dcds_session", Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{})
}

func HandleMe(w http.ResponseWriter, r *http.Request) {
	mode := store.WhitelistModeEnabled()
	// 直接解析会话 cookie（该接口同时服务登录页与已登录页面，不经过 AuthMiddleware）
	if c, err := r.Cookie("dcds_session"); err == nil && c.Value != "" {
		if u, err2 := store.GetSessionUser(c.Value); err2 == nil {
			middleware.WriteJSON(w, http.StatusOK, true, map[string]any{
				"user":           u,
				"whitelist_mode": mode,
			})
			return
		}
	}
	// 未登录：仍返回 whitelist_mode，供登录/注册页做模式提示
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":    false,
		"error": "未登录",
		"data":  map[string]any{"whitelist_mode": mode},
	})
}

// HandleMyIP returns the caller's detected IP (used by login/register pages).
func HandleMyIP(w http.ResponseWriter, r *http.Request) {
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{"ip": middleware.ClientIP(r)})
}
