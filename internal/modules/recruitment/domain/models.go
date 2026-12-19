package domain

import (
	"encoding/json"
	"time"

	"csu-teamup/internal/shared"
)

type RecruitmentFields struct {
	Seeking       bool              `json:"seeking,omitempty" gorm:"not null;default:false"`
	LinkedCard    bool              `json:"linked_card,omitempty" gorm:"not null;default:false"`
	RolePlan      []Role            `json:"role_plan,omitempty" gorm:"serializer:json;type:jsonb"`
	Weekday       int               `json:"weekday,omitempty" gorm:"not null;default:0"`
	RepeatUntil   string            `json:"repeat_until,omitempty" gorm:"not null;default:''"`
	Title         string            `json:"title"`
	Description   string            `json:"description"`
	Requirements  string            `json:"requirements"`
	TimeType      string            `json:"time_type"`
	StartAt       *time.Time        `json:"start_at"`
	EndAt         *time.Time        `json:"end_at"`
	TimeNote      string            `json:"time_note"`
	LocationType  string            `json:"location_type"`
	Location      string            `json:"location"`
	Deadline      time.Time         `json:"deadline" gorm:"index"`
	Capacity      int               `json:"capacity"`
	ExternalCount int               `json:"external_count"`
	Visibility    string            `json:"visibility"`
	FeeType       string            `json:"fee_type"`
	FeeNote       string            `json:"fee_note"`
	Tags          []string          `json:"tags" gorm:"serializer:json;type:jsonb"`
	Extra         map[string]string `json:"extra" gorm:"serializer:json;type:jsonb"`
}

type Recruitment struct {
	RoleAvailability []RoleAvailability `json:"role_availability,omitempty" gorm:"-"`
	ContactMode      string             `json:"contact_mode" gorm:"not null;default:EXTERNAL"`
	TermsVersion     int                `json:"-" gorm:"not null;default:1"`
	Reserved         int                `json:"reserved_count" gorm:"-"`
	ID               shared.ID          `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	OwnerID          shared.ID          `json:"owner_id,string" gorm:"index"`
	PublisherID      shared.ID          `json:"-"`
	Category         string             `json:"category"`
	JoinMode         string             `json:"join_mode"`
	SchoolID         shared.ID          `json:"school_id,string" gorm:"index"`
	CampusID         shared.ID          `json:"campus_id,string"`
	CityID           shared.ID          `json:"city_id,string" gorm:"index"`
	SchoolName       string             `json:"school_name"`
	CampusName       string             `json:"campus_name"`
	CityName         string             `json:"city_name"`
	VerificationID   shared.ID          `json:"-"`
	RecruitmentFields
	RecruitStatus    string    `json:"recruit_status"`
	ActivityStatus   string    `json:"activity_status"`
	ModerationStatus string    `json:"moderation_status"`
	ModerationReason string    `json:"-"`
	ActivityReason   string    `json:"activity_reason,omitempty"`
	Version          int       `json:"version"`
	CapacityLimit    int       `json:"-"`
	MemberCount      int       `json:"member_count"`
	CreatedAt        time.Time `json:"published_at" gorm:"index"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type ResumeIntent struct {
	UserID        shared.ID `json:"-" gorm:"primaryKey;autoIncrement:false"`
	RecruitmentID shared.ID `json:"recruitment_id,string" gorm:"primaryKey;autoIncrement:false"`
	CreatedAt     time.Time `json:"created_at"`
	ExpiresAt     time.Time `json:"expires_at" gorm:"index"`
}

type Draft struct {
	ID        shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	UserID    shared.ID `json:"-" gorm:"index"`
	Payload   []byte    `json:"-"`
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Application struct {
	RoleID             string     `json:"role_id,omitempty" gorm:"not null;default:''"`
	Flexible           bool       `json:"flexible" gorm:"not null;default:false"`
	TermsVersion       int        `json:"terms_version" gorm:"not null;default:1"`
	Reconfirm          bool       `json:"-" gorm:"not null;default:false"`
	WaitRequest        string     `json:"wait_request,omitempty" gorm:"not null;default:''"`
	IntendedRole       string     `json:"intended_role,omitempty" gorm:"not null;default:''"`
	Held               bool       `json:"-" gorm:"not null;default:false"`
	NudgedAt           *time.Time `json:"nudged_at,omitempty"`
	ID                 shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	RecruitmentID      shared.ID  `json:"recruitment_id,string" gorm:"index:application_person"`
	UserID             shared.ID  `json:"user_id,string" gorm:"index;index:application_person"`
	AttemptNo          int        `json:"attempt_no"`
	Message            string     `json:"message"`
	Status             string     `json:"status"`
	Reason             string     `json:"reason,omitempty"`
	RecruitmentVersion int        `json:"recruitment_version"`
	Method             string     `json:"method"`
	CreatedAt          time.Time  `json:"created_at"`
	DecidedAt          *time.Time `json:"decided_at,omitempty"`
}

type Membership struct {
	RoleID        string     `json:"role_id,omitempty" gorm:"not null;default:''"`
	ID            shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	RecruitmentID shared.ID  `json:"recruitment_id,string" gorm:"index"`
	UserID        shared.ID  `json:"user_id,string" gorm:"index"`
	Role          string     `json:"role"`
	JoinedAt      time.Time  `json:"joined_at"`
	LeftAt        *time.Time `json:"left_at,omitempty"`
	ExitReason    string     `json:"exit_reason,omitempty"`
	Removed       bool       `json:"removed"`
}

type Transfer struct {
	ServerTime    *time.Time `json:"server_time,omitempty" gorm:"-"`
	ID            shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	RecruitmentID shared.ID  `json:"recruitment_id,string" gorm:"index"`
	FromUser      shared.ID  `json:"from_user,string"`
	ToUser        shared.ID  `json:"to_user,string" gorm:"index"`
	Status        string     `json:"status"`
	Version       int        `json:"version"`
	ExpiresAt     time.Time  `json:"expires_at"`
}

type Contact struct {
	ID            shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	RecruitmentID shared.ID `json:"-" gorm:"index"`
	Type          string    `json:"type"`
	Encrypted     []byte    `json:"-"`
	AssetID       shared.ID `json:"asset_id,string,omitempty"`
	Note          string    `json:"note,omitempty"`
}

type Idempotency struct {
	Actor     string `gorm:"primaryKey"`
	Action    string `gorm:"primaryKey"`
	Key       string `gorm:"primaryKey"`
	Digest    string
	Response  json.RawMessage `gorm:"type:jsonb"`
	CreatedAt time.Time       `gorm:"index"`
}

type ContactView struct {
	Contact
	Value string `json:"value,omitempty"`
}

// The last public arrangement is saved once per team version. Applicants and
// invitees retain the version they actually saw, even across several edits.
type AdmissionRevision struct {
	RecruitmentID shared.ID       `gorm:"primaryKey;autoIncrement:false"`
	Version       int             `gorm:"primaryKey;autoIncrement:false"`
	Snapshot      json.RawMessage `gorm:"type:jsonb;not null"`
	Changed       string
	CreatedAt     time.Time
}
