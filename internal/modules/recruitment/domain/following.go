package domain

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"csu-teamup/internal/shared"
)

type FavoriteSettings struct {
	DeadlineEnabled bool `json:"deadline_enabled"`
	LowEnabled      bool `json:"low_enabled"`
	OpenEnabled     bool `json:"open_enabled"`
}

type Favorite struct {
	UserID        shared.ID `json:"-" gorm:"primaryKey;autoIncrement:false"`
	RecruitmentID shared.ID `json:"recruitment_id,string" gorm:"primaryKey;autoIncrement:false;index"`
	FavoriteSettings
	Version       int        `json:"version"`
	LastState     string     `json:"-"`
	LastRemaining int        `json:"-"`
	DueAt         *time.Time `json:"-" gorm:"index"`
	CreatedAt     time.Time  `json:"created_at"`
}

type FavoriteEvent struct {
	ID            shared.ID `gorm:"primaryKey;autoIncrement:false"`
	UserID        shared.ID `gorm:"uniqueIndex:favorite_event"`
	RecruitmentID shared.ID `gorm:"uniqueIndex:favorite_event;index"`
	Window        string    `gorm:"uniqueIndex:favorite_event"`
	Kind          string
	CreatedAt     time.Time
}

func (f Favorite) CapacityEvent(state string, remaining int) string {
	if state != "OPEN" || remaining < 1 {
		return ""
	}
	if f.OpenEnabled && shared.OneOf(f.LastState, "PAUSED", "FULL") {
		return "FAVORITE_OPEN"
	}
	if f.LowEnabled && f.LastState == "OPEN" && f.LastRemaining >= 2 && remaining == 1 {
		return "FAVORITE_LOW"
	}
	return ""
}

type FilterFields struct {
	Seeking      bool      `json:"seeking,omitempty" gorm:"not null;default:false"`
	StartAfter   string    `json:"start_after,omitempty" gorm:"not null;default:''"`
	Evening      bool      `json:"evening" gorm:"not null;default:false"`
	FeeType      string    `json:"fee_type" gorm:"not null;default:''"`
	SchoolID     shared.ID `json:"school_id,string,omitempty"`
	CampusID     shared.ID `json:"campus_id,string,omitempty"`
	CityID       shared.ID `json:"city_id,string,omitempty"`
	Category     string    `json:"category"`
	Keyword      string    `json:"q"`
	TimeFilter   string    `json:"time"`
	LocationType string    `json:"location_type"`
	JoinMode     string    `json:"join_mode"`
	IncludeFull  bool      `json:"include_full"`
}

func (f *FilterFields) Normalize() error {
	f.Keyword = strings.TrimSpace(f.Keyword)
	if *f == (FilterFields{}) {
		return shared.Problem(422, "no_subscription_filters")
	}
	if f.Seeking && f.Category != "COMPETITION" || f.SchoolID < 0 || f.CityID < 0 || f.CampusID < 0 || f.CampusID != 0 && f.SchoolID == 0 || f.CityID != 0 && f.SchoolID != 0 ||
		!shared.ValidLength(f.Keyword, 0, 50) || !shared.ValidLength(f.Category, 0, 64) ||
		!ValidStartFilter(f.TimeFilter, f.StartAfter, f.Evening, f.Seeking) || !shared.OneOf(f.FeeType, "", "FREE", "AA", "OTHER") || !shared.OneOf(f.JoinMode, "", "DIRECT", "APPLICATION") || !shared.OneOf(f.LocationType, "", "ONLINE", "OFFLINE") {
		return shared.ErrInvalid
	}
	return nil
}

type Subscription struct {
	ReviewRequired bool      `json:"-" gorm:"not null;default:false"`
	MatchVersion   int       `json:"match_version" gorm:"not null;default:1"`
	ID             shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	UserID         shared.ID `json:"-" gorm:"uniqueIndex:subscription_rule"`
	Fingerprint    string    `json:"-" gorm:"uniqueIndex:subscription_rule"`
	FilterFields
	Name      string    `json:"name"`
	Paused    bool      `json:"paused"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Version   int       `json:"version"`
}

type SubscriptionMatch struct {
	RecruitmentID  shared.ID `gorm:"primaryKey;autoIncrement:false"`
	SubscriptionID shared.ID `gorm:"primaryKey;autoIncrement:false"`
	UserID         shared.ID `gorm:"index"`
	Version        int
	CreatedAt      time.Time
}

func ValidStartFilter(day, clock string, evening, seeking bool) bool {
	if clock == "" {
		return ValidDateFilter(day, evening)
	}
	if evening || seeking || len(clock) != 5 {
		return false
	}
	_, err := time.Parse("2006-01-02T15:04", day+"T"+clock)
	return err == nil
}

func ValidDateFilter(value string, evening bool) bool {
	if value == "undated" {
		return !evening
	}
	if shared.OneOf(value, "", "today", "tomorrow", "week", "weekend", "recurring") {
		return true
	}
	_, err := time.Parse(time.DateOnly, value)
	return err == nil
}

func SearchTerms(q string) []string {
	words := strings.Fields(strings.ToLower(q))
	slices.Sort(words)
	return slices.Compact(words)
}

// SubscriptionKey returns the canonical input to the per-user uniqueness check.
// Normalize must run first. Keep the user's displayed keyword order intact.
func (f FilterFields) SubscriptionKey(matchVersion int) ([]byte, error) {
	if matchVersion == 1 {
		// Field order, omitted IDs and absence of a version prefix are part
		// of the original HMAC input. Pausing a rule must preserve that key.
		return json.Marshal(struct {
			SchoolID     shared.ID `json:"school_id,string,omitempty"`
			CampusID     shared.ID `json:"campus_id,string,omitempty"`
			CityID       shared.ID `json:"city_id,string,omitempty"`
			Category     string    `json:"category"`
			Keyword      string    `json:"q"`
			TimeFilter   string    `json:"time"`
			LocationType string    `json:"location_type"`
			JoinMode     string    `json:"join_mode"`
			IncludeFull  bool      `json:"include_full"`
		}{f.SchoolID, f.CampusID, f.CityID, f.Category, strings.ToLower(f.Keyword), f.TimeFilter, f.LocationType, f.JoinMode, f.IncludeFull})
	}
	// Preserve existing fingerprints for equivalent all-day and evening rules.
	switch f.StartAfter {
	case "00:00":
		f.StartAfter = ""
	case "18:00":
		f.StartAfter, f.Evening = "", true
	}
	f.Keyword = strings.Join(SearchTerms(f.Keyword), " ")
	return json.Marshal([]any{matchVersion, f})
}

type DiscoveryResume struct {
	UserID shared.ID `json:"-" gorm:"primaryKey;autoIncrement:false"`
	FilterFields
	Sort          string    `json:"sort"`
	HideConflicts bool      `json:"hide_conflicts"`
	ExpiresAt     time.Time `json:"expires_at" gorm:"index"`
}
