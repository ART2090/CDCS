package model

import "time"

const (
	TimeFormat = "2006-01-02 15:04:05"
	DateFormat = "2006-01-02"

	RoleAdmin = "admin"
	RoleUser  = "user"

	ActionRegister = "register"
	ActionTransfer = "transfer"
	ActionReceive  = "receive"
	ActionReject   = "reject"
	ActionArchive  = "archive"

	StatusPending  = "pending"
	StatusAccepted = "accepted"
	StatusRejected = "rejected"
	StatusArchived = "archived"

	ArchivePending  = "待移交"
	ArchiveComplete = "已移交"
	ArchiveCancelled = "已撤销"
)

var Classifications = []string{"非密级", "内部", "秘密", "机密", "绝密"}

func Now() string   { return time.Now().Format(TimeFormat) }
func Today() string { return time.Now().Format(DateFormat) }

type User struct {
	ID           int    `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	RealName     string `json:"real_name"`
	Role         string `json:"role"`
	CreatedAt    string `json:"created_at"`
}

type IssueUnit struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
}

type Document struct {
	ID             int    `json:"id"`
	DocNo          string `json:"doc_no"`
	IssueYear      string `json:"issue_year"`
	IssueSeq       string `json:"issue_seq"`
	Title          string `json:"title"`
	Classification string `json:"classification"`
	ClassYears     int    `json:"class_years"`
	IssuingUnit    string `json:"issuing_unit"`
	ReceiveDate    string `json:"receive_date"`
	Copies         int    `json:"copies"`
	CopyNo         int    `json:"copy_no"`
	Notes          string `json:"notes"`
	CreatedBy      int    `json:"created_by"`
	CreatedAt      string `json:"created_at"`
}

type Transfer struct {
	ID         int    `json:"id"`
	DocID      int    `json:"doc_id"`
	FromUserID *int   `json:"from_user_id"`
	ToUserID   *int   `json:"to_user_id"`
	Action     string `json:"action"`
	Status     string `json:"status"`
	Remark     string `json:"remark"`
	CreatedAt  string `json:"created_at"`
}

type Archive struct {
	ID          int    `json:"id"`
	ArchiveNo   string `json:"archive_no"`
	Status      string `json:"status"`
	ArchivedBy  int    `json:"archived_by"`
	CreatedAt   string `json:"created_at"`
	CompletedAt string `json:"completed_at"`
}

type ArchiveItem struct {
	ID         int `json:"id"`
	ArchiveID  int `json:"archive_id"`
	DocumentID int `json:"document_id"`
}

type AuditLog struct {
	ID          int    `json:"id"`
	ActorUserID int    `json:"actor_user_id"`
	Action      string `json:"action"`
	TargetDesc  string `json:"target_desc"`
	IP          string `json:"ip"`
	CreatedAt   string `json:"created_at"`
}

type Session struct {
	Token     string `json:"token"`
	UserID    int    `json:"user_id"`
	IP        string `json:"ip"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
}

// WhitelistEntry describes one IP whitelist row, with bound user info joined.
type WhitelistEntry struct {
	ID        int     `json:"id"`
	IP        string  `json:"ip"`
	UserID    *int    `json:"user_id"`
	Username  *string `json:"username"`
	RealName  *string `json:"real_name"`
	Remark    string  `json:"remark"`
	CreatedAt string  `json:"created_at"`
}

// DocState is the derived current state of a document (latest transfer resolved).
type DocState struct {
	Document
	Latest *Transfer `json:"latest"`
	Holder *User     `json:"holder"` // current holder when accepted
	Target *User     `json:"target"` // awaiting user when pending
	Status string    `json:"status"` // pending / accepted / archived
}

type ArchiveDetail struct {
	Archive
	ArchiverName string        `json:"archiver_name"`
	Items        []ArchivedDoc `json:"items"`
}

type ArchivedDoc struct {
	Document
	LastTransfer *Transfer `json:"last_transfer"`
}

type TodoItem struct {
	ID             int    `json:"id"`
	DocNo          string `json:"doc_no"`
	Title          string `json:"title"`
	Classification string `json:"classification"`
	IssuingUnit    string `json:"issuing_unit"`
	ReceiveDate    string `json:"receive_date"`
	FromName       string `json:"from_name"`
	TransferRemark string `json:"transfer_remark"`
	CreatedAt      string `json:"created_at"`
}
