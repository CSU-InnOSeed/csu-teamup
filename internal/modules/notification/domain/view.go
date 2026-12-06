package domain

type NotificationView struct {
	Notification
	ActionPending bool `json:"action_pending"`
}
