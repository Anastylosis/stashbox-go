package stashbox

import (
	"context"
	"time"
)

// AuditAction is something a moderator did.
type AuditAction string

// The actions the audit log keeps.
const (
	AuditEditDeleted    AuditAction = "EDIT_DELETE"
	AuditEditAmended    AuditAction = "EDIT_AMENDMENT"
	AuditCommentUpdated AuditAction = "EDIT_COMMENT_UPDATE"
	AuditCommentHidden  AuditAction = "EDIT_COMMENT_HIDE"
)

// Audit is an entry in the audit log.
type Audit struct {
	ID         string      `json:"id"`
	Action     AuditAction `json:"action"`
	User       *UserRef    `json:"user"`
	TargetID   string      `json:"target_id"`
	TargetType string      `json:"target_type"`
	// Data is JSON, with what was there before.
	Data    string    `json:"data"`
	Reason  string    `json:"reason"`
	Created time.Time `json:"created_at"`
}

const auditFields = ` id action user {` + userRefFields + `} target_id target_type data reason created_at `

// AuditFilter narrows an audit query.
type AuditFilter struct {
	Action AuditAction
	// UserID is the moderator.
	UserID string
}

// FindAudits returns one page of the audit log, newest first, and how many
// entries match in all; admins only. page counts from 1; perPage 0 means 25.
func (c *Client) FindAudits(ctx context.Context, filter AuditFilter, page, perPage int) ([]Audit, int, error) {
	q := newCriteria()
	q.str("action", string(filter.Action))
	q.str("user_id", filter.UserID)
	if q.err != nil {
		return nil, 0, q.err
	}
	return findPage[Audit](ctx, c, "queryModAudits", "audits", "ModAuditQueryInput", auditFields, q.m, page, perPage)
}
