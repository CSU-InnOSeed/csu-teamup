package domain

import (
	"time"

	"csu-teamup/internal/shared"
)

type User struct {
	ID                  shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	Email               *string    `json:"email,omitempty" gorm:"uniqueIndex"`
	Phone               *string    `json:"phone,omitempty" gorm:"uniqueIndex"`
	Username            *string    `json:"username,omitempty"`
	PendingUsername     string     `json:"pending_username,omitempty"`
	UsernameRequestID   shared.ID  `json:"username_request_id,string,omitempty"`
	UsernameRejected    bool       `json:"username_rejected,omitempty"`
	NicknameNextAt      *time.Time `json:"nickname_next_at,omitempty"`
	PasswordHash        []byte     `json:"-"`
	Nickname            string     `json:"nickname"`
	AvatarID            shared.ID  `json:"avatar_id,string,omitempty"`
	Bio                 string     `json:"bio"`
	Interests           []string   `json:"interests" gorm:"serializer:json;type:jsonb"`
	Skills              []string   `json:"skills" gorm:"serializer:json;type:jsonb"`
	Status              string     `json:"status"`
	Reason              string     `json:"-"`
	AuthVersion         int64      `json:"-"`
	Agreement           string     `json:"-"`
	CreatedAt           time.Time  `json:"created_at"`
	DeletionRequestedAt *time.Time `json:"deletion_requested_at,omitempty"`
}

type Admin struct {
	ID           shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	Username     string    `json:"username" gorm:"uniqueIndex"`
	PasswordHash []byte    `json:"-"`
	Status       string    `json:"status"`
	AuthVersion  int64     `json:"-"`
	MustChange   bool      `json:"must_change_password"`
}

type Role struct {
	Code string `json:"code" gorm:"primaryKey"`
}

type Permission struct {
	Code string `json:"code" gorm:"primaryKey"`
}

type AdminRole struct {
	AdminID  shared.ID `json:"admin_id,string" gorm:"primaryKey;autoIncrement:false"`
	RoleCode string    `json:"role" gorm:"primaryKey"`
}

type RolePermission struct {
	RoleCode       string `gorm:"primaryKey"`
	PermissionCode string `gorm:"primaryKey"`
}

type Principal struct {
	ID      shared.ID
	Realm   string
	Family  string
	Version int64
}

type Proof struct {
	Phone     string `json:"phone"`
	Challenge string `json:"challenge_id"`
	Code      string `json:"code"`
}

type EmailProof struct {
	Email     string `json:"email"`
	Challenge string `json:"challenge_id"`
	Code      string `json:"code"`
}

type DeletionProof struct {
	Phone     string `json:"phone,omitempty"`
	Email     string `json:"email,omitempty"`
	Challenge string `json:"challenge_id"`
	Code      string `json:"code"`
}

type Profile struct {
	ID        shared.ID `json:"id,string"`
	Nickname  string    `json:"nickname"`
	AvatarID  shared.ID `json:"avatar_id,string,omitempty"`
	Bio       string    `json:"bio"`
	Interests []string  `json:"interests"`
	Skills    []string  `json:"skills"`
	SchoolID  shared.ID `json:"school_id,string,omitempty"`
	CampusID  shared.ID `json:"campus_id,string,omitempty"`
	School    string    `json:"school,omitempty"`
	Verified  bool      `json:"verified"`
}
