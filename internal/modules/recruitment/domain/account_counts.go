package domain

type AccountCounts struct {
	PendingInvitations  int64
	Owned               int64
	Joined              int64
	PendingApplications int64
	PendingTransfers    int64
}
