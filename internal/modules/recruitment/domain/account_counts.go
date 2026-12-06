package domain

type AccountCounts struct {
	Owned               int64
	Joined              int64
	PendingApplications int64
	PendingTransfers    int64
}
