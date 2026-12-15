package domain

type AccountCounts struct {
	PendingWaitlist     int64
	PendingInvitations  int64
	Owned               int64
	Joined              int64
	PendingApplications int64
	PendingTransfers    int64
}
