package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"CDCS/internal/db"
	"CDCS/internal/model"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
	ErrForbidden     = errors.New("forbidden")
	ErrConflict      = errors.New("conflict")
)

// ---------- users ----------

func CreateUser(username, passwordHash, realName string, isAdmin bool) (*model.User, error) {
	role := model.RoleUser
	if isAdmin {
		role = model.RoleAdmin
	}
	res, err := db.DB.Exec(`INSERT INTO users(username, password_hash, real_name, role, created_at) VALUES(?,?,?,?,?)`,
		username, passwordHash, realName, role, model.Now())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, ErrAlreadyExists
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	u := &model.User{ID: int(id), Username: username, PasswordHash: passwordHash, RealName: realName, Role: role}
	u.CreatedAt = model.Now()
	return u, nil
}

func GetUserByID(id int) (*model.User, error) {
	row := db.DB.QueryRow(`SELECT id, username, password_hash, real_name, role, created_at FROM users WHERE id=?`, id)
	u := &model.User{}
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.RealName, &u.Role, &u.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

func GetUserByUsername(username string) (*model.User, error) {
	row := db.DB.QueryRow(`SELECT id, username, password_hash, real_name, role, created_at FROM users WHERE username=?`, username)
	u := &model.User{}
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.RealName, &u.Role, &u.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

func ListUsers() ([]model.User, error) {
	rows, err := db.DB.Query(`SELECT id, username, password_hash, real_name, role, created_at FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.User, 0)
	for rows.Next() {
		var u model.User
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.RealName, &u.Role, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func CountUsers() (int, error) {
	var n int
	err := db.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func IsAdminExists() (bool, error) {
	var n int
	err := db.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role='admin'`).Scan(&n)
	return n > 0, err
}

func UpdateUserRealName(id int, name string) error {
	_, err := db.DB.Exec(`UPDATE users SET real_name=? WHERE id=?`, name, id)
	return err
}

func SetUserRole(id int, role string) error {
	_, err := db.DB.Exec(`UPDATE users SET role=? WHERE id=?`, role, id)
	return err
}

func TransferAdmin(fromID, toID int) error {
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE users SET role='user' WHERE id=?`, fromID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE users SET role='admin' WHERE id=?`, toID); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- sessions ----------

func CreateSession(token string, userID int, ip string, ttl time.Duration) error {
	now := time.Now()
	_, err := db.DB.Exec(`INSERT INTO sessions(token, user_id, ip, created_at, expires_at) VALUES(?,?,?,?,?)`,
		token, userID, ip, now.Format(model.TimeFormat), now.Add(ttl).Format(model.TimeFormat))
	return err
}

func GetSessionUser(token string) (*model.User, error) {
	row := db.DB.QueryRow(`SELECT user_id, expires_at FROM sessions WHERE token=?`, token)
	var userID int
	var expiresAt string
	if err := row.Scan(&userID, &expiresAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	exp, err := time.Parse(model.TimeFormat, expiresAt)
	if err != nil || time.Now().After(exp) {
		return nil, ErrNotFound
	}
	return GetUserByID(userID)
}

func DeleteSession(token string) error {
	_, err := db.DB.Exec(`DELETE FROM sessions WHERE token=?`, token)
	return err
}

// ---------- settings ----------

func GetSetting(key string) (string, error) {
	var v string
	err := db.DB.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

func SetSetting(key, value string) error {
	_, err := db.DB.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func WhitelistModeEnabled() bool {
	v, _ := GetSetting("whitelist_mode")
	return v == "on"
}

// ---------- whitelist ----------

type WhitelistEntry = model.WhitelistEntry

func ListWhitelist() ([]WhitelistEntry, error) {
	rows, err := db.DB.Query(`SELECT w.id, w.ip, w.user_id, u.username, u.real_name, w.remark, w.created_at
		FROM ip_whitelist w LEFT JOIN users u ON u.id = w.user_id ORDER BY w.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WhitelistEntry, 0)
	for rows.Next() {
		var e WhitelistEntry
		if err := rows.Scan(&e.ID, &e.IP, &e.UserID, &e.Username, &e.RealName, &e.Remark, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func WhitelistContainsIP(ip string) (bool, error) {
	var n int
	err := db.DB.QueryRow(`SELECT COUNT(*) FROM ip_whitelist WHERE ip=?`, ip).Scan(&n)
	return n > 0, err
}

// WhitelistUserByIP returns the bound user id for the IP (nil if unbound or absent).
func WhitelistUserByIP(ip string) (*int, error) {
	var uid sql.NullInt64
	err := db.DB.QueryRow(`SELECT user_id FROM ip_whitelist WHERE ip=?`, ip).Scan(&uid)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if !uid.Valid {
		return nil, nil
	}
	v := int(uid.Int64)
	return &v, nil
}

func AddWhitelist(ip string, userID *int, remark string) error {
	var uid any
	if userID != nil {
		uid = *userID
	}
	_, err := db.DB.Exec(`INSERT INTO ip_whitelist(ip, user_id, remark, created_at) VALUES(?,?,?,?)`,
		ip, uid, remark, model.Now())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return ErrAlreadyExists
		}
		return err
	}
	return nil
}

func UpdateWhitelist(id int, ip string, userID *int, remark string) error {
	var uid any
	if userID != nil {
		uid = *userID
	}
	_, err := db.DB.Exec(`UPDATE ip_whitelist SET ip=?, user_id=?, remark=? WHERE id=?`, ip, uid, remark, id)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return ErrAlreadyExists
		}
		return err
	}
	return nil
}

func DeleteWhitelist(id int) error {
	_, err := db.DB.Exec(`DELETE FROM ip_whitelist WHERE id=?`, id)
	return err
}

func BindWhitelistByIP(ip string, userID int) error {
	_, err := db.DB.Exec(`UPDATE ip_whitelist SET user_id=? WHERE ip=?`, userID, ip)
	return err
}

// ---------- allowed segments（登录/注册页可访问网段） ----------

type AllowedSegment struct {
	ID        int    `json:"id"`
	CIDR      string `json:"cidr"`
	Note      string `json:"note"`
	CreatedAt string `json:"created_at"`
}

func ListAllowedSegments() ([]AllowedSegment, error) {
	rows, err := db.DB.Query(`SELECT id, cidr, note, created_at FROM allowed_segments ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AllowedSegment, 0)
	for rows.Next() {
		var s AllowedSegment
		if err := rows.Scan(&s.ID, &s.CIDR, &s.Note, &s.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func AddAllowedSegment(cidr, note string) error {
	_, err := db.DB.Exec(`INSERT INTO allowed_segments(cidr, note, created_at) VALUES(?,?,?)`,
		cidr, note, model.Now())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return ErrAlreadyExists
		}
		return err
	}
	return nil
}

func DeleteAllowedSegment(id int) error {
	_, err := db.DB.Exec(`DELETE FROM allowed_segments WHERE id=?`, id)
	return err
}

// CIDRContainsIP 判断 ip 是否落在 cidr 内；cidr 若是裸 IP（无掩码）则按精确匹配。
func CIDRContainsIP(cidr, ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	if _, n, err := net.ParseCIDR(cidr); err == nil {
		return n.Contains(parsed)
	}
	return strings.TrimSpace(cidr) == ip
}

// SegmentAllowsIP 返回 ip 是否落在任一已配置网段内（登录/注册页访问判定）。
func SegmentAllowsIP(ip string) bool {
	rows, err := db.DB.Query(`SELECT cidr FROM allowed_segments`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cidr string
		if rows.Scan(&cidr) != nil {
			continue
		}
		if CIDRContainsIP(cidr, ip) {
			return true
		}
	}
	return false
}

// ---------- issuing units ----------

func ListUnits() ([]model.IssueUnit, error) {
	rows, err := db.DB.Query(`SELECT id, name, created_at FROM issuing_units ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.IssueUnit, 0)
	for rows.Next() {
		var u model.IssueUnit
		if err := rows.Scan(&u.ID, &u.Name, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func AddUnit(name string) (*model.IssueUnit, error) {
	// ignore duplicates silently (return existing)
	res, err := db.DB.Exec(`INSERT INTO issuing_units(name, created_at) VALUES(?,?)`, name, model.Now())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			rows := db.DB.QueryRow(`SELECT id, name, created_at FROM issuing_units WHERE name=?`, name)
			var u model.IssueUnit
			if err := rows.Scan(&u.ID, &u.Name, &u.CreatedAt); err == nil {
				return &u, nil
			}
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &model.IssueUnit{ID: int(id), Name: name, CreatedAt: model.Now()}, nil
}

func UpdateUnit(id int, name string) error {
	res, err := db.DB.Exec(`UPDATE issuing_units SET name=? WHERE id=?`, name, id)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return ErrAlreadyExists
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func DeleteUnit(id int) error {
	_, err := db.DB.Exec(`DELETE FROM issuing_units WHERE id=?`, id)
	return err
}

// ---------- documents & transfers ----------

func scanDocument(row interface{ Scan(...any) error }) (*model.Document, error) {
	var d model.Document
	err := row.Scan(&d.ID, &d.DocNo, &d.IssueYear, &d.IssueSeq, &d.Title, &d.Classification,
		&d.ClassYears, &d.IssuingUnit, &d.ReceiveDate, &d.Copies, &d.CopyNo, &d.Notes, &d.CreatedBy, &d.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &d, nil
}

const docCols = `id, doc_no, issue_year, issue_seq, title, classification, class_years, issuing_unit, receive_date, copies, copy_no, notes, created_by, created_at`

func GetDocument(id int) (*model.Document, error) {
	return scanDocument(db.DB.QueryRow(`SELECT `+docCols+` FROM documents WHERE id=?`, id))
}

func ListDocuments() ([]model.Document, error) {
	rows, err := db.DB.Query(`SELECT ` + docCols + ` FROM documents ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Document, 0)
	for rows.Next() {
		d, err := scanDocument(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// RegisterDocument creates one document (a single copy) plus its register transfer.
func RegisterDocument(d *model.Document, creatorID int, remark string) (int, error) {
	tx, err := db.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO documents(doc_no, issue_year, issue_seq, title, classification, class_years, issuing_unit, receive_date, copies, copy_no, notes, created_by, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		d.DocNo, d.IssueYear, d.IssueSeq, d.Title, d.Classification, d.ClassYears, d.IssuingUnit, d.ReceiveDate,
		d.Copies, d.CopyNo, d.Notes, creatorID, model.Now())
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO transfers(doc_id, from_user_id, to_user_id, action, status, remark, created_at)
		VALUES(?,NULL,?,?,?,?,?)`, id, creatorID, model.ActionRegister, model.StatusAccepted, remark, model.Now()); err != nil {
		return 0, err
	}
	return int(id), tx.Commit()
}

func insertTransferTx(tx *sql.Tx, docID int, from, to *int, action, status, remark string) error {
	var f, t any
	if from != nil {
		f = *from
	}
	if to != nil {
		t = *to
	}
	_, err := tx.Exec(`INSERT INTO transfers(doc_id, from_user_id, to_user_id, action, status, remark, created_at)
		VALUES(?,?,?,?,?,?,?)`, docID, f, t, action, status, remark, model.Now())
	return err
}

func InsertTransfer(docID int, from, to *int, action, status, remark string) error {
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := insertTransferTx(tx, docID, from, to, action, status, remark); err != nil {
		return err
	}
	return tx.Commit()
}

func latestTransferQuery(q interface {
	QueryRow(string, ...any) *sql.Row
}, docID int) (*model.Transfer, error) {
	row := q.QueryRow(`SELECT id, doc_id, from_user_id, to_user_id, action, status, remark, created_at
		FROM transfers WHERE doc_id=? ORDER BY id DESC LIMIT 1`, docID)
	var t model.Transfer
	var f, to sql.NullInt64
	err := row.Scan(&t.ID, &t.DocID, &f, &to, &t.Action, &t.Status, &t.Remark, &t.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if f.Valid {
		v := int(f.Int64)
		t.FromUserID = &v
	}
	if to.Valid {
		v := int(to.Int64)
		t.ToUserID = &v
	}
	return &t, nil
}

func LatestTransfer(docID int) (*model.Transfer, error) {
	return latestTransferQuery(db.DB, docID)
}

func TransferHistory(docID int) ([]model.Transfer, error) {
	rows, err := db.DB.Query(`SELECT id, doc_id, from_user_id, to_user_id, action, status, remark, created_at
		FROM transfers WHERE doc_id=? ORDER BY id`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Transfer, 0)
	for rows.Next() {
		var t model.Transfer
		var f, to sql.NullInt64
		if err := rows.Scan(&t.ID, &t.DocID, &f, &to, &t.Action, &t.Status, &t.Remark, &t.CreatedAt); err != nil {
			return nil, err
		}
		if f.Valid {
			v := int(f.Int64)
			t.FromUserID = &v
		}
		if to.Valid {
			v := int(to.Int64)
			t.ToUserID = &v
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListMyHandledDocIDs 返回用户实际经手过的文件 ID：
// from_user_id=me（转出/拒收/归档时持有等）或 to_user_id=me 且已接收/登记（accepted）。
// 排除"当前待办未接收"（to_user_id=me 且 pending）的情形。
func ListMyHandledDocIDs(uid int) ([]int, error) {
	rows, err := db.DB.Query(`SELECT DISTINCT doc_id FROM transfers
		WHERE from_user_id=? OR (to_user_id=? AND status='accepted') ORDER BY doc_id`, uid, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ---------- current holder helpers ----------

// HolderOf returns the current holder user id (latest accepted register/receive) or nil.
func HolderOf(docID int) (*int, error) {
	t, err := LatestTransfer(docID)
	if err != nil || t == nil {
		return nil, err
	}
	if t.Status == model.StatusAccepted && t.ToUserID != nil {
		uid := *t.ToUserID
		u, err := GetUserByID(uid)
		if err != nil {
			return nil, err
		}
		_ = u
		return t.ToUserID, nil
	}
	return nil, nil
}

// ---------- batch flow operations ----------

// ReceiveDocs: user receives pending docs (must be pending to them).
func ReceiveDocs(userID int, docIDs []int) error {
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range docIDs {
		t, err := latestTransferQuery(tx, id)
		if err != nil {
			return err
		}
		if t == nil || t.Status != model.StatusPending || t.ToUserID == nil || *t.ToUserID != userID {
			return fmt.Errorf("文件#%d 不在您的待办清单中", id)
		}
		if err := insertTransferTx(tx, id, &userID, &userID, model.ActionReceive, model.StatusAccepted, "接收"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RejectAndTransferDocs: user rejects pending docs and forwards each to target.
// remark 为必填的拒收原因，会记录在拒收流水（并显示在流转时间线）中。
func RejectAndTransferDocs(userID, targetID int, docIDs []int, remark string) error {
	if targetID == userID {
		return errors.New("不能转交给自己")
	}
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	reason := strings.TrimSpace(remark)
	for _, id := range docIDs {
		t, err := latestTransferQuery(tx, id)
		if err != nil {
			return err
		}
		if t == nil || t.Status != model.StatusPending || t.ToUserID == nil || *t.ToUserID != userID {
			return fmt.Errorf("文件#%d 不在您的待办清单中", id)
		}
		rejectRemark := "拒收"
		if reason != "" {
			rejectRemark = reason
		}
		if err := insertTransferTx(tx, id, &userID, nil, model.ActionReject, model.StatusRejected, rejectRemark); err != nil {
			return err
		}
		if err := insertTransferTx(tx, id, &userID, &targetID, model.ActionTransfer, model.StatusPending, "拒收后转交"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// TransferDocs: current holder (or admin) transfers docs to target.
func TransferDocs(actorID, targetID int, docIDs []int, isAdmin bool) error {
	if targetID == actorID {
		return errors.New("不能转交给自己")
	}
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range docIDs {
		t, err := latestTransferQuery(tx, id)
		if err != nil {
			return err
		}
		if t == nil {
			return fmt.Errorf("文件#%d 不存在", id)
		}
		if t.Status == model.StatusArchived {
			return fmt.Errorf("文件#%d 已归档，不能转交", id)
		}
		var from *int
		if t.Status == model.StatusAccepted && t.ToUserID != nil {
			from = t.ToUserID
		}
		// non-admin must be the current holder
		if !isAdmin {
			if from == nil || *from != actorID {
				return fmt.Errorf("文件#%d 不在您的持有中，不能转交", id)
			}
		}
		if from == nil {
			from = &actorID
		}
		if *from == targetID {
			return fmt.Errorf("文件#%d 已在目标用户手中，不能转交给自己", id)
		}
		remark := "转交"
		if isAdmin && from != nil && *from != actorID {
			remark = "管理员代转"
		}
		if err := insertTransferTx(tx, id, from, &targetID, model.ActionTransfer, model.StatusPending, remark); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ArchiveDocs archives docs into one archive record.
func ArchiveDocs(adminID int, docIDs []int) (*model.Archive, error) {
	if len(docIDs) == 0 {
		return nil, errors.New("未选择文件")
	}
	tx, err := db.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, id := range docIDs {
		t, err := latestTransferQuery(tx, id)
		if err != nil {
			return nil, err
		}
		if t == nil {
			return nil, fmt.Errorf("文件#%d 不存在", id)
		}
		if t.Status == model.StatusArchived {
			return nil, fmt.Errorf("文件#%d 已归档", id)
		}
	}
	// generate archive_no
	day := time.Now().Format("2006-01-02")
	dayDigits := time.Now().Format("20060102")
	var n int
	_ = tx.QueryRow(`SELECT COUNT(*) FROM archives WHERE created_at LIKE ?`, day+"%").Scan(&n)
	no := fmt.Sprintf("GD-%s-%03d", dayDigits, n+1)
	res, err := tx.Exec(`INSERT INTO archives(archive_no, status, archived_by, created_at) VALUES(?,?,?,?)`,
		no, model.ArchivePending, adminID, model.Now())
	if err != nil {
		return nil, err
	}
	aid, _ := res.LastInsertId()
	for _, id := range docIDs {
		if _, err := tx.Exec(`INSERT INTO archive_items(archive_id, document_id) VALUES(?,?)`, aid, id); err != nil {
			return nil, err
		}
		// mark each doc archived; from = current holder
		t, _ := latestTransferQuery(tx, id)
		var from *int
		if t != nil && t.Status == model.StatusAccepted && t.ToUserID != nil {
			from = t.ToUserID
		}
		if err := insertTransferTx(tx, id, from, nil, model.ActionArchive, model.StatusArchived, "归档 "+no); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	a := &model.Archive{ID: int(aid), ArchiveNo: no, Status: model.ArchivePending, ArchivedBy: adminID, CreatedAt: model.Now()}
	return a, nil
}

// GetArchive returns archive with items and docs.
func GetArchive(id int) (*model.ArchiveDetail, error) {
	row := db.DB.QueryRow(`SELECT a.id, a.archive_no, a.status, a.archived_by, u.real_name, a.created_at, a.completed_at
		FROM archives a LEFT JOIN users u ON u.id=a.archived_by WHERE a.id=?`, id)
	ad := &model.ArchiveDetail{}
	var archiver sql.NullString
	var completed sql.NullString
	if err := row.Scan(&ad.ID, &ad.ArchiveNo, &ad.Status, &ad.ArchivedBy, &archiver, &ad.CreatedAt, &completed); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	ad.ArchiverName = archiver.String
	ad.CompletedAt = completed.String
	rows, err := db.DB.Query(`SELECT document_id FROM archive_items WHERE archive_id=? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	var docIDs []int
	for rows.Next() {
		var did int
		if err := rows.Scan(&did); err != nil {
			rows.Close()
			return nil, err
		}
		docIDs = append(docIDs, did)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, did := range docIDs {
		d, err := scanDocument(db.DB.QueryRow(`SELECT `+docCols+` FROM documents WHERE id=?`, did))
		if err != nil {
			return nil, err
		}
		lt, _ := LatestTransfer(did)
		ad.Items = append(ad.Items, model.ArchivedDoc{Document: *d, LastTransfer: lt})
	}
	return ad, nil
}

func ListArchives() ([]model.Archive, error) {
	rows, err := db.DB.Query(`SELECT id, archive_no, status, archived_by, created_at, IFNULL(completed_at,'') FROM archives ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Archive, 0)
	for rows.Next() {
		var a model.Archive
		if err := rows.Scan(&a.ID, &a.ArchiveNo, &a.Status, &a.ArchivedBy, &a.CreatedAt, &a.CompletedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func CompleteArchive(id int) error {
	res, err := db.DB.Exec(`UPDATE archives SET status=?, completed_at=? WHERE id=?`,
		model.ArchiveComplete, model.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// RevokeArchive cancels a pending archive record and reverts its docs to the
// pre-archive state (deletes the "归档 {no}" transfer rows so the latest transfer
// again determines holder/status). Returns the archive number for the audit log.
func RevokeArchive(id int) (string, error) {
	tx, err := db.DB.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var status, no string
	if err := tx.QueryRow(`SELECT status, archive_no FROM archives WHERE id=?`, id).Scan(&status, &no); err != nil {
		if err == sql.ErrNoRows {
			return "", ErrNotFound
		}
		return "", err
	}
	if status != model.ArchivePending {
		return "", errors.New("仅待移交的归档记录可撤销")
	}
	if _, err := tx.Exec(`DELETE FROM transfers WHERE action=? AND remark=?`,
		model.ActionArchive, "归档 "+no); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`UPDATE archives SET status=?, completed_at=NULL WHERE id=?`,
		model.ArchiveCancelled, id); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return no, nil
}

// ---------- audit ----------

func AddAudit(actorID int, action, desc, ip string) error {
	_, err := db.DB.Exec(`INSERT INTO audit_logs(actor_user_id, action, target_desc, ip, created_at) VALUES(?,?,?,?,?)`,
		actorID, action, desc, ip, model.Now())
	return err
}

func ListAudit(limit int) ([]model.AuditLog, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := db.DB.Query(`SELECT id, actor_user_id, action, target_desc, ip, created_at FROM audit_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AuditLog, 0)
	for rows.Next() {
		var a model.AuditLog
		if err := rows.Scan(&a.ID, &a.ActorUserID, &a.Action, &a.TargetDesc, &a.IP, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
