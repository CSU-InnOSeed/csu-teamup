package domain

import "time"

type NotificationView struct {
	Notification
	DueAt         *time.Time `json:"due_at,omitempty"`
	ServerTime    *time.Time `json:"server_time,omitempty"`
	Held          bool       `json:"held,omitempty"`
	ActionOnly    bool       `json:"action_only,omitempty"`
	GroupSize     int64      `json:"group_size,omitempty"`
	GroupTotal    int64      `json:"group_total,omitempty"`
	PendingTotal  int64      `json:"pending_total,omitempty"`
	PlaceSummary  string     `json:"place_summary,omitempty"`
	TermsSummary  string     `json:"terms_summary,omitempty"`
	ActionPending bool       `json:"action_pending"`
}
