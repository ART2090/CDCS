package handler

import (
	"database/sql"
	"net/http"
	"sort"
	"strconv"

	"CDCS/internal/middleware"
	"CDCS/internal/model"
	"CDCS/internal/store"
)

func loadDocState(docID int) (*model.DocState, error) {
	d, err := store.GetDocument(docID)
	if err != nil {
		return nil, err
	}
	lt, err := store.LatestTransfer(docID)
	if err != nil {
		return nil, err
	}
	st := &model.DocState{Document: *d, Latest: lt}
	if lt == nil {
		st.Status = ""
		return st, nil
	}
	st.Status = lt.Status
	if lt.Status == model.StatusAccepted && lt.ToUserID != nil {
		if u, err := store.GetUserByID(*lt.ToUserID); err == nil {
			st.Holder = u
		}
	}
	if lt.Status == model.StatusPending && lt.ToUserID != nil {
		if u, err := store.GetUserByID(*lt.ToUserID); err == nil {
			st.Target = u
		}
	}
	return st, nil
}

func buildTodos(uid int) ([]map[string]any, error) {
	storeDocs, err := store.ListDocuments()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, d := range storeDocs {
		lt, err := store.LatestTransfer(d.ID)
		if err != nil {
			continue
		}
		if lt == nil || lt.Status != model.StatusPending || lt.ToUserID == nil || *lt.ToUserID != uid {
			continue
		}
		from := ""
		if lt.FromUserID != nil {
			if u, err := store.GetUserByID(*lt.FromUserID); err == nil {
				from = u.RealName + "(" + u.Username + ")"
			}
		}
		out = append(out, map[string]any{
			"doc":      d,
			"from":     from,
			"transfer": lt,
			"doc_id":   d.ID,
		})
	}
	return out, nil
}

func HandleTodos(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	todos, err := buildTodos(u.ID)
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, true, todos)
}

func HandleMyDocs(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	storeDocs, err := store.ListDocuments()
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	out := []map[string]any{}
	for _, d := range storeDocs {
		lt, err := store.LatestTransfer(d.ID)
		if err != nil {
			continue
		}
		if lt == nil || lt.Status != model.StatusAccepted || lt.ToUserID == nil || *lt.ToUserID != u.ID {
			continue
		}
		out = append(out, map[string]any{
			"doc":    d,
			"latest": lt,
			"doc_id": d.ID,
		})
	}
	middleware.WriteJSON(w, http.StatusOK, true, out)
}

// myTouchAction 返回该流水动作对"我"而言的简短描述。
func myTouchAction(t *model.Transfer, fromIsMe bool) string {
	switch t.Action {
	case model.ActionRegister:
		return "登记建档"
	case model.ActionReceive:
		return "接收"
	case model.ActionTransfer:
		if fromIsMe {
			return "转出"
		}
		return "转入"
	case model.ActionReject:
		return "拒收"
	case model.ActionArchive:
		return "归档"
	}
	return t.Action
}

// HandleHistory 返回当前用户经手过的全部文件及其经手记录。
// 经手 = 流水记录中 from_user_id==me，或 to_user_id==me 且状态为 accepted（登记/接收）；
// 排除"当前待办未接收"（to_user_id==me 且 pending）。普通用户与管理员通用。
func HandleHistory(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	docIDs, err := store.ListMyHandledDocIDs(u.ID)
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	out := []map[string]any{}
	for _, id := range docIDs {
		doc, err := store.GetDocument(id)
		if err != nil {
			continue
		}
		history, err := store.TransferHistory(id)
		if err != nil {
			continue
		}
		myTouches := []map[string]any{}
		for _, t := range history {
			fromIsMe := t.FromUserID != nil && *t.FromUserID == u.ID
			toIsMeAccepted := t.ToUserID != nil && *t.ToUserID == u.ID && t.Status == model.StatusAccepted
			if !fromIsMe && !toIsMeAccepted {
				continue
			}
			fromName, toName := "", ""
			if t.FromUserID != nil {
				if f, err := store.GetUserByID(*t.FromUserID); err == nil {
					fromName = f.RealName + "(" + f.Username + ")"
				}
			}
			if t.ToUserID != nil {
				if to, err := store.GetUserByID(*t.ToUserID); err == nil {
					toName = to.RealName + "(" + to.Username + ")"
				}
			}
			myTouches = append(myTouches, map[string]any{
				"action":     myTouchAction(&t, fromIsMe),
				"transfer":   t,
				"from_name":  fromName,
				"to_name":    toName,
				"created_at": t.CreatedAt,
			})
		}
		if len(myTouches) == 0 {
			continue
		}
		st, err := loadDocState(id)
		if err != nil {
			continue
		}
		statusText := ""
		holder := ""
		switch st.Status {
		case model.StatusPending:
			statusText = "流转中·待接收"
			if st.Target != nil {
				holder = st.Target.RealName
			}
		case model.StatusAccepted:
			statusText = "在办·持有中"
			if st.Holder != nil {
				holder = st.Holder.RealName
			}
		case model.StatusArchived:
			statusText = "已归档"
		}
		last := myTouches[len(myTouches)-1]
		out = append(out, map[string]any{
			"doc":          doc,
			"doc_id":       id,
			"my_touches":   myTouches,
			"latest":       st.Latest,
			"status":       st.Status,
			"status_text":  statusText,
			"holder":       holder,
			"last_touched": last["created_at"].(string),
		})
	}
	// 按我最近一次经手时间倒序
	sort.Slice(out, func(i, j int) bool {
		return out[i]["last_touched"].(string) > out[j]["last_touched"].(string)
	})
	middleware.WriteJSON(w, http.StatusOK, true, out)
}

// HandleDocDetail shows a doc's full info + history. Access:
// admin always; normal users only if related (todo/hold/history).
func HandleDocDetail(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	d, err := store.GetDocument(id)
	if err != nil {
		middleware.WriteErr(w, http.StatusNotFound, "文件不存在")
		return
	}
	history, err := store.TransferHistory(id)
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	if u.Role != model.RoleAdmin {
		related := false
		for _, t := range history {
			if (t.FromUserID != nil && *t.FromUserID == u.ID) || (t.ToUserID != nil && *t.ToUserID == u.ID) {
				related = true
				break
			}
		}
		if !related {
			middleware.WriteErr(w, http.StatusForbidden, "无权查看该文件")
			return
		}
	}
	var historyOut []map[string]any
	for _, t := range history {
		fromName, toName := "", ""
		if t.FromUserID != nil {
			if f, err := store.GetUserByID(*t.FromUserID); err == nil {
				fromName = f.RealName + "(" + f.Username + ")"
			}
		}
		if t.ToUserID != nil {
			if to, err := store.GetUserByID(*t.ToUserID); err == nil {
				toName = to.RealName + "(" + to.Username + ")"
			}
		}
		historyOut = append(historyOut, map[string]any{
			"transfer":  t,
			"from_name": fromName,
			"to_name":   toName,
		})
	}
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{
		"doc":     d,
		"history": historyOut,
	})
}

func readIntIDs(r *http.Request) ([]int, error) {
	var req struct {
		IDs []int `json:"ids"`
	}
	if err := middleware.ReadJSON(r, &req); err != nil {
		return nil, err
	}
	if len(req.IDs) == 0 {
		return nil, store.ErrConflict
	}
	return req.IDs, nil
}

type batchReq struct {
	IDs      []int  `json:"ids"`
	ToUserID int    `json:"to_user_id"`
	Remark   string `json:"remark"`
}

// readBatchReq decodes ids + target user in one pass (body can only be read once).
func readBatchReq(r *http.Request) (batchReq, error) {
	var req batchReq
	if err := middleware.ReadJSON(r, &req); err != nil {
		return req, err
	}
	if len(req.IDs) == 0 {
		return req, store.ErrConflict
	}
	if req.ToUserID <= 0 {
		return req, store.ErrConflict
	}
	if _, err := store.GetUserByID(req.ToUserID); err != nil {
		return req, store.ErrNotFound
	}
	return req, nil
}

func HandleBatchReceive(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	ids, err := readIntIDs(r)
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数错误")
		return
	}
	if err := store.ReceiveDocs(u.ID, ids); err != nil {
		middleware.WriteErr(w, http.StatusConflict, err.Error())
		return
	}
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{"count": len(ids)})
}

func HandleBatchReject(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	req, err := readBatchReq(r)
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "请选择接收用户")
		return
	}
	req.Remark = middleware.Clean(req.Remark)
	if req.Remark == "" {
		middleware.WriteErr(w, http.StatusBadRequest, "请填写拒收原因")
		return
	}
	if err := store.RejectAndTransferDocs(u.ID, req.ToUserID, req.IDs, req.Remark); err != nil {
		middleware.WriteErr(w, http.StatusConflict, err.Error())
		return
	}
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{"count": len(req.IDs)})
}

func HandleBatchTransfer(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	req, err := readBatchReq(r)
	if err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "请选择接收用户")
		return
	}
	if err := store.TransferDocs(u.ID, req.ToUserID, req.IDs, u.Role == model.RoleAdmin); err != nil {
		middleware.WriteErr(w, http.StatusConflict, err.Error())
		return
	}
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{"count": len(req.IDs)})
}

// HandleRegisterDoc registers a new document (any authenticated user).
func HandleRegisterDoc(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	var req struct {
		ReceiveDate    string `json:"receive_date"`
		IssuingUnit    string `json:"issuing_unit"`
		IssueYear      string `json:"issue_year"`
		IssueSeq       string `json:"issue_seq"`
		Copies         int    `json:"copies"`
		Title          string `json:"title"`
		Classification string `json:"classification"`
		ClassYears     int    `json:"class_years"`
		Notes          string `json:"notes"`
	}
	if err := middleware.ReadJSON(r, &req); err != nil {
		middleware.WriteErr(w, http.StatusBadRequest, "参数格式错误")
		return
	}
	req.ReceiveDate = middleware.Clean(req.ReceiveDate)
	req.IssuingUnit = middleware.Clean(req.IssuingUnit)
	req.IssueYear = middleware.Clean(req.IssueYear)
	req.IssueSeq = middleware.Clean(req.IssueSeq)
	req.Title = middleware.Clean(req.Title)
	req.Classification = middleware.Clean(req.Classification)
	if req.ReceiveDate == "" {
		req.ReceiveDate = model.Today()
	}
	if req.IssueYear == "" {
		middleware.WriteErr(w, http.StatusBadRequest, "请填写发文年份")
		return
	}
	if req.IssueSeq == "" {
		middleware.WriteErr(w, http.StatusBadRequest, "请填写发文序号")
		return
	}
	if req.IssuingUnit == "" {
		middleware.WriteErr(w, http.StatusBadRequest, "请填写来文单位")
		return
	}
	if req.Title == "" {
		middleware.WriteErr(w, http.StatusBadRequest, "请填写文件标题")
		return
	}
	valid := false
	for _, c := range model.Classifications {
		if c == req.Classification {
			valid = true
			break
		}
	}
	if !valid {
		middleware.WriteErr(w, http.StatusBadRequest, "密级选项无效")
		return
	}
	// 密级年份：0=未选（不限），最长 10 年；非法值回退 0
	if req.ClassYears < 0 || req.ClassYears > 10 {
		req.ClassYears = 0
	}
	if req.Copies < 1 {
		req.Copies = 1
	}
	// add new unit to the list for later use
	_, _ = store.AddUnit(req.IssuingUnit)

	docNo := "〔" + req.IssueYear + "〕" + req.IssueSeq + "号"
	created := 0
	for i := 1; i <= req.Copies; i++ {
		d := &model.Document{
			DocNo: docNo, IssueYear: req.IssueYear, IssueSeq: req.IssueSeq,
			Title: req.Title, Classification: req.Classification, ClassYears: req.ClassYears,
			IssuingUnit: req.IssuingUnit,
			ReceiveDate: req.ReceiveDate, Copies: req.Copies, CopyNo: i, Notes: req.Notes,
		}
		remark := "管理员登记"
		if u.Role != model.RoleAdmin {
			remark = "登记入库"
		}
		id, err := store.RegisterDocument(d, u.ID, remark)
		if err != nil {
			middleware.WriteErr(w, http.StatusInternalServerError, "登记失败")
			return
		}
		created++
		_ = id
	}
	ip := middleware.IPFrom(r.Context())
	_ = store.AddAudit(u.ID, "register_doc", "登记文件 "+docNo+"《"+req.Title+"》 共"+strconv.Itoa(created)+"份", ip)
	middleware.WriteJSON(w, http.StatusOK, true, map[string]any{"count": created, "doc_no": docNo})
}

// users list exposed to frontend for selection dialogs
func HandleUserList(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r.Context())
	users, err := store.ListUsers()
	if err != nil {
		middleware.WriteErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	out := []map[string]any{}
	for _, us := range users {
		if us.ID == u.ID && u.Role != model.RoleAdmin {
			continue // non-admin doesn't see self in transfer target list
		}
		out = append(out, map[string]any{
			"id": us.ID, "username": us.Username, "real_name": us.RealName, "role": us.Role,
		})
	}
	middleware.WriteJSON(w, http.StatusOK, true, out)
}

var _ = sql.ErrNoRows // keep import if unused later
