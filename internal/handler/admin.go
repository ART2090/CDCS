package handler

import (
	"net"
	"net/http"
	"strconv"
	"strings"

	"CDCS/internal/middleware"
	"CDCS/internal/model"
	"CDCS/internal/store"
)

// ---------- whitelist ----------

func HandleWhitelistList(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListWhitelist()
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, true, list)
}

func HandleWhitelistMode(w http.ResponseWriter, r *http.Request) {
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{"enabled": store.WhitelistModeEnabled()})
}

func HandleWhitelistSetMode(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := middleware.ReadJSON(r, &req); err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	v := "off"
	if req.Enabled {
		v = "on"
	}
	if err := store.SetSetting("whitelist_mode", v); err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	_ = store.AddAudit(u.ID, "whitelist_mode", "切换IP白名单严格模式: "+v, middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{"enabled": req.Enabled})
}

func HandleWhitelistAdd(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	var req struct {
		IP     string `json:"ip"`
		UserID *int   `json:"user_id"`
		Remark string `json:"remark"`
	}
	if err := middleware.ReadJSON(r, &req); err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	ip := strings.TrimSpace(req.IP)
	if net.ParseIP(ip) == nil {
		middleware.WriteErr(w, http.StatusBadRequest, "IP地址格式不正确")
		return
	}
	if req.UserID != nil {
		if _, err := store.GetUserByID(*req.UserID); err != nil {
			middleware.WriteErr(w, http.StatusBadRequest, "绑定的用户不存在")
			return
		}
	}
	if err := store.AddWhitelist(ip, req.UserID, strings.TrimSpace(req.Remark)); err != nil {
		if err == store.ErrAlreadyExists {
			middleware.WriteErr(w, http.StatusConflict, "该IP已在白名单中")
			return
		}
		middleware.WriteErr(w, http.StatusInternalServerError, "添加失败")
		return
	}
	_ = store.AddAudit(u.ID, "whitelist_add", "添加白名单IP "+ip, middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{})
}

func HandleWhitelistUpdate(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	var req struct {
		IP     string `json:"ip"`
		UserID *int   `json:"user_id"`
		Remark string `json:"remark"`
	}
	if err := middleware.ReadJSON(r, &req); err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	ip := strings.TrimSpace(req.IP)
	if net.ParseIP(ip) == nil {
		middleware.WriteErr(w, http.StatusBadRequest, "IP地址格式不正确")
		return
	}
	if err := store.UpdateWhitelist(id, ip, req.UserID, strings.TrimSpace(req.Remark)); err != nil {
		if err == store.ErrAlreadyExists {
			middleware.WriteErr(w, http.StatusConflict, "该IP已在白名单中")
			return
		}
		middleware.WriteErr(w, http.StatusInternalServerError, "更新失败")
		return
	}
	_ = store.AddAudit(u.ID, "whitelist_update", "修改白名单条目#"+strconv.Itoa(id), middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{})
}

func HandleWhitelistDelete(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	if err := store.DeleteWhitelist(id); err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "删除失败")
		return
	}
	_ = store.AddAudit(u.ID, "whitelist_delete", "删除白名单条目#"+strconv.Itoa(id), middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{})
}

// ---------- allowed segments（登录/注册页可访问网段） ----------

func HandleSegmentsList(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListAllowedSegments()
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, true, list)
}

// normalizeCIDR 将输入归一化为 CIDR：已是 /xx 或 /255.x 形式则原样返回；
// 裸 IP 补 /32（IPv4）或 /128（IPv6）。不可解析时 ok=false。
func normalizeCIDR(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	if _, _, err := net.ParseCIDR(s); err == nil {
		return s, true
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return "", false
	}
	if ip.To4() != nil {
		return s + "/32", true
	}
	return s + "/128", true
}

func HandleSegmentsAdd(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	var req struct {
		CIDR string `json:"cidr"`
		Note string `json:"note"`
	}
	if err := middleware.ReadJSON(r, &req); err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	cidr, ok := normalizeCIDR(req.CIDR)
	if !ok {
		middleware.WriteErr(w, http.StatusBadRequest, "网段格式不正确，示例：192.168.1.0/24 或单个IP 192.168.1.5")
		return
	}
	if err := store.AddAllowedSegment(cidr, strings.TrimSpace(req.Note)); err != nil {
		if err == store.ErrAlreadyExists {
			middleware.WriteErr(w, http.StatusConflict, "该网段已存在")
			return
		}
		middleware.WriteErr(w, http.StatusInternalServerError, "添加失败")
		return
	}
	_ = store.AddAudit(u.ID, "segment_add", "添加登录页可访问网段 "+cidr, middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{})
}

func HandleSegmentsDelete(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	if err := store.DeleteAllowedSegment(id); err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "删除失败")
		return
	}
	_ = store.AddAudit(u.ID, "segment_delete", "删除登录页访问网段条目#"+strconv.Itoa(id), middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{})
}

// ---------- users ----------

func HandleAdminUsers(w http.ResponseWriter, r *http.Request) {
	users, err := store.ListUsers()
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, true, users)
}

func HandleUserUpdate(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	var req struct {
		RealName string `json:"real_name"`
	}
	if err := middleware.ReadJSON(r, &req); err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	if id == u.ID {
		middleware.WriteErr(w, http.StatusBadRequest, "不能修改自己的姓名，改由新管理员操作")
		return
	}
	if err := store.UpdateUserRealName(id, strings.TrimSpace(req.RealName)); err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "更新失败")
		return
	}
	_ = store.AddAudit(u.ID, "user_update", "修改用户#"+strconv.Itoa(id)+"姓名", middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{})
}

func HandleTransferAdmin(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	var req struct {
		UserID int `json:"user_id"`
	}
	if err := middleware.ReadJSON(r, &req); err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	if req.UserID <= 0 || req.UserID == u.ID {
		middleware.WriteErr(w, http.StatusBadRequest, "请选择其他用户转交管理员权限")
		return
	}
	target, err := store.GetUserByID(req.UserID)
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "目标用户不存在")
		return
	}
	if err := store.TransferAdmin(u.ID, req.UserID); err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "转交失败")
		return
	}
	_ = store.AddAudit(u.ID, "transfer_admin",
		"管理员权限转交给 "+target.Username+"("+target.RealName+")", middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{
		"message": "管理员权限已转交给 " + target.RealName + "，您已降为普通用户",
	})
}

// ---------- flow overview ----------

func HandleFlowOverview(w http.ResponseWriter, r *http.Request) {
	storeDocs, err := store.ListDocuments()
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	out := []map[string]any{}
	for _, d := range storeDocs {
		st, err := loadDocState(d.ID)
		if err != nil {
			continue
		}
		statusText := ""
		holder := ""
		holderID := 0
		holderRole := ""
		switch st.Status {
		case model.StatusPending:
			statusText = "流转中·待接收"
			if st.Target != nil {
				holder = st.Target.RealName
				holderID = st.Target.ID
				holderRole = st.Target.Role
			}
		case model.StatusAccepted:
			statusText = "在办·持有中"
			if st.Holder != nil {
				holder = st.Holder.RealName
				holderID = st.Holder.ID
				holderRole = st.Holder.Role
			}
		case model.StatusArchived:
			statusText = "已归档"
		}
		out = append(out, map[string]any{
			"doc":         d,
			"status":      st.Status,
			"status_text": statusText,
			"holder":      holder,
			"holder_id":   holderID,
			"holder_role": holderRole,
			"latest":      st.Latest,
		})
	}
	middleware.WriteJSON(w, http.StatusOK, true, out)
}

// ---------- archive ----------

func HandleBatchArchive(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	ids, err := readIntIDs(r)
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	a, err := store.ArchiveDocs(u.ID, ids)
	if err != nil {
		middleware.WriteErr(w, http.StatusConflict, err.Error())
		return
	}
	_ = store.AddAudit(u.ID, "archive", "生成归档移交单 "+a.ArchiveNo+"（"+strconv.Itoa(len(ids))+"份文件）", middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{"archive": a})
}

func HandleArchivesList(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListArchives()
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	out := []map[string]any{}
	for _, a := range list {
		actor := ""
		if u, err := store.GetUserByID(a.ArchivedBy); err == nil {
			actor = u.RealName
		}
		out = append(out, map[string]any{
			"archive": a, "actor": actor,
		})
	}
	middleware.WriteJSON(w, http.StatusOK, true, out)
}

func HandleArchiveDetail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	ad, err := store.GetArchive(id)
	if err != nil {
		middleware.WriteErr(w, http.StatusNotFound, "归档单不存在")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, true, ad)
}

func HandleArchiveComplete(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	if err := store.CompleteArchive(id); err != nil {
		middleware.WriteErr(w, http.StatusNotFound, "归档单不存在")
		return
	}
	_ = store.AddAudit(u.ID, "archive_complete", "归档移交单#"+strconv.Itoa(id)+" 标记已移交", middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{})
}

func HandleArchiveRevoke(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	no, err := store.RevokeArchive(id)
	if err != nil {
		middleware.WriteErr(w, http.StatusConflict, err.Error())
		return
	}
	_ = store.AddAudit(u.ID, "archive_revoke", "撤销归档移交单 "+no, middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{})
}

// ---------- units ----------

func HandleUnitsList(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListUnits()
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, true, list)
}

func HandleUnitsAdd(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	var req struct {
		Name string `json:"name"`
	}
	if err := middleware.ReadJSON(r, &req); err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		middleware.WriteErr(w, http.StatusBadRequest, "请填写单位名称")
		return
	}
	un, err := store.AddUnit(name)
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "添加失败")
		return
	}
	_ = store.AddAudit(u.ID, "unit_add", "添加来文单位 "+name, middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, un)
}

func HandleUnitsUpdate(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := middleware.ReadJSON(r, &req); err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		middleware.WriteErr(w, http.StatusBadRequest, "请填写单位名称")
		return
	}
	if err := store.UpdateUnit(id, name); err != nil {
		if err == store.ErrAlreadyExists {
			middleware.WriteErr(w, http.StatusConflict, "单位名称已存在")
			return
		}
		middleware.WriteErr(w, http.StatusInternalServerError, "更新失败")
		return
	}
	_ = store.AddAudit(u.ID, "unit_update", "修改来文单位#"+strconv.Itoa(id)+"为 "+name, middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{})
}

func HandleUnitsDelete(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	if err := store.DeleteUnit(id); err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "删除失败")
		return
	}
	_ = store.AddAudit(u.ID, "unit_delete", "删除来文单位#"+strconv.Itoa(id), middleware.IPFrom(r.Context()))
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{})
}

// ---------- audit ----------

func HandleAuditList(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListAudit(300)
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	out := []map[string]any{}
	for _, a := range list {
		actor := ""
		if u, err := store.GetUserByID(a.ActorUserID); err == nil {
			actor = u.RealName + "(" + u.Username + ")"
		}
		out = append(out, map[string]any{"log": a, "actor": actor})
	}
	middleware.WriteJSON(w, http.StatusOK, true, out)
}
