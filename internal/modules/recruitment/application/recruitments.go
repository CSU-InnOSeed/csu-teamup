package application

import (
	"context"
	teamstore "csu-teamup/internal/modules/recruitment/infrastructure"
	"errors"
	"strings"
	"time"

	accountdomain "csu-teamup/internal/modules/account/domain"
	assetdomain "csu-teamup/internal/modules/asset/domain"
	campusdomain "csu-teamup/internal/modules/campus/domain"
	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RecruitInput struct {
	domain.RecruitmentFields
	Category       string         `json:"category"`
	JoinMode       string         `json:"join_mode"`
	Version        int            `json:"version"`
	Assets         []string       `json:"asset_ids"`
	Contacts       []ContactInput `json:"contacts,omitempty"`
	DraftID        shared.ID      `json:"draft_id,string,omitempty"`
	DraftVersion   int            `json:"draft_version,omitempty"`
	ConfirmChanges bool           `json:"confirm_changes,omitempty"`
}

func (s *Service) prepareRecruitment(tx *gorm.DB, user shared.ID, in RecruitInput) (domain.Recruitment, error) {
	status, err := s.Account.LockUserStatus(tx, user)
	if err != nil {
		return domain.Recruitment{}, err
	}
	if status != "ACTIVE" {
		return domain.Recruitment{}, shared.ErrForbidden
	}
	i, err := s.Campus.RequireCampus(tx, user)
	if err != nil {
		return domain.Recruitment{}, err
	}
	if in.DraftID != 0 {
		var d domain.Draft
		if err := storage.Lock(tx, &d, in.DraftID); err != nil {
			return domain.Recruitment{}, err
		}
		if d.UserID != user {
			return domain.Recruitment{}, shared.ErrMissing
		}
		if d.Version != in.DraftVersion {
			return domain.Recruitment{}, shared.ErrVersion
		}
	}
	if in.Visibility == "" {
		in.Visibility = "SCHOOL"
	}
	if in.JoinMode == "" {
		in.JoinMode = "APPLICATION"
	}
	if !shared.OneOf(in.JoinMode, "APPLICATION", "DIRECT") || len(in.Assets) > 3 || len(in.Contacts) == 0 || in.Capacity <= 1+in.ExternalCount {
		return domain.Recruitment{}, shared.ErrInvalid
	}
	var category campusdomain.Category
	if err := tx.Take(&category, "code=? AND enabled", in.Category).Error; err != nil {
		return domain.Recruitment{}, storage.Missing(err)
	}
	p, err := s.Governance.Policy(tx)
	if err != nil {
		return domain.Recruitment{}, err
	}
	if in.Capacity > p.MaxCapacity {
		return domain.Recruitment{}, shared.ErrInvalid
	}
	t := shared.Now()
	if err := in.RecruitmentFields.Validate(in.Category, t, time.Time{}, shared.Now(), 1); err != nil {
		return domain.Recruitment{}, err
	}
	var names struct{ SchoolName, CampusName, CityName string }
	if err := tx.Raw("SELECT schools.name school_name,campuses.name campus_name,cities.name city_name FROM schools, campuses, cities WHERE schools.id=? AND campuses.id=? AND cities.id=?", i.SchoolID, i.CampusID, i.CityID).Scan(&names).Error; err != nil {
		return domain.Recruitment{}, err
	}
	r := domain.Recruitment{ID: s.ID(), OwnerID: user, PublisherID: user, CapacityLimit: p.MaxCapacity, Category: in.Category, JoinMode: in.JoinMode, SchoolID: i.SchoolID, CampusID: i.CampusID, CityID: i.CityID,
		SchoolName: names.SchoolName, CampusName: names.CampusName, CityName: names.CityName, VerificationID: i.VerificationID,
		RecruitmentFields: in.RecruitmentFields, RecruitStatus: "OPEN", ActivityStatus: "ACTIVE", ModerationStatus: "NORMAL", Version: 1, MemberCount: 1, CreatedAt: t}
	return r, nil
}

func (c Commands) Publish(user shared.ID, in RecruitInput) (domain.Recruitment, error) {
	s, tx := c.service, c.tx
	r, err := s.prepareRecruitment(tx, user, in)
	if err != nil {
		return r, err
	}
	t := r.CreatedAt
	if err := tx.Create(&r).Error; err != nil {
		return r, err
	}
	if err := s.plan(tx, r, nil); err != nil {
		return r, err
	}
	if err := tx.Create(&domain.Membership{ID: s.ID(), RecruitmentID: r.ID, UserID: user, Role: "OWNER", JoinedAt: t}).Error; err != nil {
		return r, err
	}
	ids, err := shared.ParseIDs(in.Assets)
	if err != nil {
		return r, err
	}
	if err := s.Bindings.BindAssets(tx, user, r.ID, assetdomain.AssetRecruitment, ids); err != nil {
		return r, err
	}
	if err := s.replaceContacts(tx, user, r.ID, in.Contacts); err != nil {
		return r, err
	}
	if in.DraftID != 0 {
		err = tx.Delete(&domain.Draft{}, "id=? AND user_id=?", in.DraftID, user).Error
	}
	if err != nil {
		return r, err
	}
	return r, s.newMatches(tx, r)
}

func scopeAllows(r domain.Recruitment, i campusdomain.Identity, t time.Time) bool {
	return r.Visibility == "PUBLIC" || (i.Valid(t) && ((r.Visibility == "SCHOOL" && r.SchoolID == i.SchoolID) || (r.Visibility == "CITY" && r.CityID == i.CityID)))
}

// ReadableTitles applies the same visibility rules as Readable to a page of conversations.
func (s *Service) ReadableTitles(tx *gorm.DB, user shared.ID, ids []shared.ID) (map[shared.ID]string, error) {
	titles := make(map[shared.ID]string, len(ids))
	if len(ids) == 0 {
		return titles, nil
	}
	identity, err := s.Campus.Identity(tx, user)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		domain.Recruitment
		IsMember bool
	}
	err = tx.Table("recruitments r").
		Select(`r.id, r.title, r.visibility, r.school_id, r.city_id,
			EXISTS (SELECT 1 FROM memberships m WHERE m.recruitment_id=r.id AND m.user_id=? AND m.left_at IS NULL) AS is_member`, user).
		Where("r.id IN ? AND r.moderation_status='NORMAL'", ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	now := shared.Now()
	for _, row := range rows {
		if row.IsMember || scopeAllows(row.Recruitment, identity, now) {
			titles[row.ID] = row.Title
		}
	}
	return titles, nil
}

func (s *Service) Readable(tx *gorm.DB, user, id shared.ID) (domain.Recruitment, domain.Membership, error) {
	var r domain.Recruitment
	if err := tx.Take(&r, "id=? AND moderation_status='NORMAL'", id).Error; err != nil {
		return r, domain.Membership{}, storage.Missing(err)
	}
	m, err := teamstore.CurrentMembership(tx, user, id)
	if err != nil || m.ID != 0 {
		return r, m, err
	}
	i, err := s.Campus.Identity(tx, user)
	if err != nil {
		return r, m, err
	}
	if !scopeAllows(r, i, shared.Now()) {
		return r, m, shared.ErrMissing
	}
	return r, m, nil
}

func (r *Service) ContactAccess(tx *gorm.DB, user, id shared.ID) (domain.Recruitment, error) {
	recruitment, member, err := r.Readable(tx, user, id)
	if err != nil {
		return recruitment, err
	}
	if member.ID == 0 || recruitment.ActivityStatus != "ACTIVE" {
		return recruitment, shared.ErrMissing
	}
	i, err := r.Campus.Identity(tx, user)
	if err != nil {
		return recruitment, err
	}
	if !i.Valid(shared.Now()) {
		return recruitment, shared.ErrMissing
	}
	return recruitment, nil
}

type Browse struct {
	User, School, Campus, City, PreferredCity, Cursor shared.ID
	Scope, Category, Keyword, Location, Mode, Time    string
	IncludeFull                                       bool
	Limit                                             int
}

type Feed struct {
	Items      []RecruitmentView `json:"items"`
	NextCursor shared.ID         `json:"next_cursor,string,omitempty"`
}

// Keep search, sharing of filters and new-publish matching on one predicate.
// Preferred city and cursor only sort or paginate discovery results.
func browseQuery(db *gorm.DB, p Browse, i campusdomain.Identity, t time.Time) (*gorm.DB, error) {
	q := db.Model(&domain.Recruitment{}).Where("moderation_status='NORMAL' AND activity_status='ACTIVE' AND recruit_status='OPEN' AND deadline>?", t).
		Where("EXISTS (SELECT 1 FROM identities owner_identity JOIN users ON users.id=owner_identity.user_id WHERE owner_identity.user_id=recruitments.owner_id AND owner_identity.revoked_at IS NULL AND owner_identity.valid_until>? AND users.status='ACTIVE')", t)
	if i.Valid(t) {
		q = q.Where("(visibility='PUBLIC' OR (visibility='SCHOOL' AND school_id=?) OR (visibility='CITY' AND city_id=?))", i.SchoolID, i.CityID)
	} else {
		q = q.Where("visibility='PUBLIC'")
	}
	if !shared.OneOf(p.Scope, "", "school", "city", "all") || !shared.OneOf(p.Location, "", "ONLINE", "OFFLINE") || !shared.OneOf(p.Mode, "", "APPLICATION", "DIRECT") {
		return nil, shared.ErrInvalid
	}
	if p.Scope == "school" && p.School == 0 {
		p.School = i.SchoolID
	}
	if p.Scope == "city" && p.City == 0 {
		p.City = i.CityID
	}
	if p.School != 0 {
		q = q.Where("school_id=?", p.School)
	}
	if p.City != 0 {
		q = q.Where("city_id=?", p.City)
	}
	if p.Campus != 0 {
		q = q.Where("campus_id=?", p.Campus)
	}
	if p.Category != "" {
		q = q.Where("category=?", p.Category)
	}
	if p.Location != "" {
		q = q.Where("location_type=?", p.Location)
	}
	if p.Mode != "" {
		q = q.Where("join_mode=?", p.Mode)
	}
	if !p.IncludeFull {
		q = q.Where("EXISTS (SELECT 1 FROM team_availability t WHERE t.id=recruitments.id AND t.remaining>0)")
	}
	if keyword := strings.TrimSpace(p.Keyword); keyword != "" {
		if !shared.ValidLength(keyword, 1, 50) {
			return nil, shared.ErrInvalid
		}
		token := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(keyword) + "%"
		q = q.Where(`(title ILIKE ? ESCAPE '!' OR description ILIKE ? ESCAPE '!' OR COALESCE(tags::text,'') ILIKE ? ESCAPE '!'
			OR EXISTS (SELECT 1 FROM jsonb_each_text(NULLIF(extra, 'null'::jsonb)) AS field
				WHERE field.value ILIKE ? ESCAPE '!'))`, token, token, token, token)
	}
	switch p.Time {
	case "":
	case "today", "week":
		y, m, d := t.In(shared.Shanghai()).Date()
		start := time.Date(y, m, d, 0, 0, 0, 0, shared.Shanghai())
		days := 1
		if p.Time == "week" {
			days = 7
		}
		q = q.Where(`EXISTS(SELECT 1 FROM occurrences o WHERE o.recruitment_id=recruitments.id
		 AND o.status='SCHEDULED' AND o.start_at>=? AND o.start_at<?
		 AND (recruitments.time_type<>'WEEKLY' OR o.start_at>?))`, start, start.AddDate(0, 0, days), t)
	case "recurring":
		q = q.Where("time_type IN ('RECURRING','FLEXIBLE','WEEKLY')")
	default:
		return nil, shared.ErrInvalid
	}
	return q, nil
}

func (s *Service) Discover(ctx context.Context, p Browse) (Feed, error) {
	db := s.DB.WithContext(ctx)
	i, err := s.Campus.Identity(db, p.User)
	if err != nil {
		return Feed{}, err
	}
	t := shared.Now()
	q, err := browseQuery(db, p, i, t)
	if err != nil {
		return Feed{}, err
	}
	if p.PreferredCity != 0 {
		const cityRank = "CASE WHEN city_id=? THEN 1 ELSE 0 END"
		if p.Cursor != 0 {
			q = q.Where("("+cityRank+",created_at,id) < (SELECT "+cityRank+",created_at,id FROM recruitments WHERE id=?)",
				p.PreferredCity, p.PreferredCity, p.Cursor)
		}
		q = q.Clauses(clause.OrderBy{Expression: clause.Expr{
			SQL: cityRank + " DESC,created_at DESC,id DESC", Vars: []any{p.PreferredCity},
		}})
	} else {
		q = q.Order("created_at DESC,id DESC")
		if p.Cursor != 0 {
			q = q.Where("(created_at,id) < (SELECT created_at,id FROM recruitments WHERE id=?)", p.Cursor)
		}
	}
	limit := p.Limit
	if limit < 1 {
		limit = 20
	}
	limit = min(limit, 50)
	var rows []domain.Recruitment
	if err := q.Limit(limit + 1).Find(&rows).Error; err != nil {
		return Feed{}, err
	}
	result := Feed{Items: make([]RecruitmentView, 0, len(rows))}
	if len(rows) > limit {
		result.NextCursor = rows[limit-1].ID
		rows = rows[:limit]
	}
	for _, r := range rows {
		item, err := s.recruitmentView(db, r, p.User, i, domain.Membership{})
		if err != nil {
			return Feed{}, err
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

type Capabilities struct {
	WaitID                shared.ID `json:"wait_id,string,omitempty"`
	CanWait               bool      `json:"can_wait"`
	ConvertID             shared.ID `json:"convert_id,string,omitempty"`
	InvitationID          shared.ID `json:"invitation_id,string,omitempty"`
	CanApply              bool      `json:"can_apply"`
	CanJoin               bool      `json:"can_join"`
	CanManage             bool      `json:"can_manage"`
	CanEdit               bool      `json:"can_edit"`
	CanDecideApplications bool      `json:"can_decide_applications"`
	CanResume             bool      `json:"can_resume"`
	CanViewContacts       bool      `json:"can_view_contacts"`
	CanLeave              bool      `json:"can_leave"`
	Reason                string    `json:"reason,omitempty"`
}

type RecruitmentView struct {
	Sessions  []domain.Slot `json:"sessions"`
	Favorited bool          `json:"favorited"`
	domain.Recruitment
	Status       string                `json:"status"`
	Confirmed    int                   `json:"confirmed_count"`
	Remaining    int                   `json:"remaining_count"`
	Assets       []string              `json:"asset_ids"`
	Owner        accountdomain.Profile `json:"owner"`
	Capabilities Capabilities          `json:"capabilities"`
}

func (s *Service) effectiveState(tx *gorm.DB, r *domain.Recruitment, t time.Time) (string, error) {
	if err := tx.Table("team_availability").Select("reserved").Where("id=?", r.ID).Scan(&r.Reserved).Error; err != nil {
		return "", err
	}
	state := r.StateAt(t)
	if r.ActivityStatus == "ACTIVE" && r.ModerationStatus == "NORMAL" && r.RecruitStatus == "OPEN" {
		i, err := s.Campus.Identity(tx, r.OwnerID)
		if err != nil {
			return "", err
		}
		if !i.Valid(t) {
			state = "PAUSED"
		}
	}
	return state, nil
}

func (s *Service) recruitmentView(tx *gorm.DB, r domain.Recruitment, user shared.ID, i campusdomain.Identity, m domain.Membership) (RecruitmentView, error) {
	t := shared.Now()
	state, err := s.effectiveState(tx, &r, t)
	if err != nil {
		return RecruitmentView{}, err
	}
	p, err := s.Account.Profile(tx, r.OwnerID)
	if err != nil {
		return RecruitmentView{}, err
	}
	var saved bool
	if user != 0 {
		if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM favorites WHERE user_id=? AND recruitment_id=?)", user, r.ID).Scan(&saved).Error; err != nil {
			return RecruitmentView{}, err
		}
	}
	if r.ActivityStatus != "ACTIVE" {
		summary := domain.Recruitment{ID: r.ID, OwnerID: r.OwnerID, Category: r.Category, RecruitStatus: r.RecruitStatus, ActivityStatus: r.ActivityStatus,
			ModerationStatus: r.ModerationStatus, ActivityReason: r.ActivityReason, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, MemberCount: r.MemberCount,
			RecruitmentFields: domain.RecruitmentFields{Title: r.Title, Capacity: r.Capacity, ExternalCount: r.ExternalCount}}
		return RecruitmentView{Favorited: saved, Recruitment: summary, Status: state, Confirmed: r.MemberCount + r.ExternalCount, Assets: []string{},
			Owner: accountdomain.Profile{ID: p.ID, Nickname: p.Nickname}, Capabilities: Capabilities{Reason: state}}, nil
	}
	assets, err := s.Bindings.AssetIDs(tx, assetdomain.AssetRecruitment, r.ID)
	if err != nil {
		return RecruitmentView{}, err
	}
	manage := user != 0 && r.OwnerID == user
	verifiedOwner := manage && i.Valid(t)
	invite, err := pendingInvite(tx, r.ID, user)
	if err != nil {
		return RecruitmentView{}, err
	}
	c := Capabilities{CanManage: manage, CanEdit: verifiedOwner,
		CanDecideApplications: verifiedOwner && r.RecruitStatus != "CLOSED" && t.Before(r.Deadline),
		CanResume:             verifiedOwner && r.RecruitStatus == "PAUSED" && t.Before(r.Deadline),
		CanViewContacts:       m.ID != 0 && i.Valid(t), CanLeave: m.ID != 0 && r.OwnerID != user}
	if user != 0 && m.ID == 0 && i.Valid(t) && !manage && invite == 0 {
		if err := s.waitCapabilities(tx, r, user, state, &c); err != nil {
			return RecruitmentView{}, err
		}
	}
	switch {
	case m.ID != 0:
		c.Reason = "already_member"
	case user == 0:
		c.Reason = "authentication_required"
	case !i.Valid(t):
		c.Reason = "campus_verification_required"
	case !scopeAllows(r, i, t):
		c.Reason = "not_accessible"
	case invite != 0:
		c.InvitationID, c.Reason = invite, "invitation_pending"
	case c.WaitID != 0:
		c.Reason = "already_waiting"
	case state != "OPEN":
		c.Reason = state
	default:
		var restricted int64
		if err := tx.Model(&domain.Membership{}).Where("recruitment_id=? AND user_id=? AND (removed OR left_at IS NULL)", r.ID, user).Count(&restricted).Error; err != nil {
			return RecruitmentView{}, err
		}
		if restricted > 0 {
			c.Reason = "already_member_or_removed"
			break
		}
		var a domain.Application
		err := tx.Take(&a, "recruitment_id=? AND user_id=? AND status IN ('REJECTED','PENDING')", r.ID, user).Error
		if err == nil {
			c.Reason = a.Status
			break
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return RecruitmentView{}, err
		}
		c.CanJoin = r.JoinMode == "DIRECT"
		c.CanApply = r.JoinMode == "APPLICATION"
	}
	slots, err := remainingSlots(tx, r, t)
	if err != nil {
		return RecruitmentView{}, err
	}
	return RecruitmentView{Sessions: slots, Favorited: saved, Recruitment: r, Status: state, Confirmed: r.MemberCount + r.ExternalCount, Remaining: r.Remaining(), Assets: assets, Owner: p, Capabilities: c}, nil
}

func (s *Service) Recruitment(ctx context.Context, user, id shared.ID) (RecruitmentView, error) {
	db := s.DB.WithContext(ctx)
	r, m, err := s.Readable(db, user, id)
	if err != nil {
		return RecruitmentView{}, err
	}
	i, err := s.Campus.Identity(db, user)
	if err != nil {
		return RecruitmentView{}, err
	}
	return s.recruitmentView(db, r, user, i, m)
}

func sameTime(a, b *time.Time) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Equal(*b)
}

func (c Commands) EditRecruitment(user, id shared.ID, in RecruitInput) (domain.Recruitment, error) {
	s, tx := c.service, c.tx
	var r domain.Recruitment
	if err := storage.Lock(tx, &r, id); err != nil {
		return r, err
	}
	if r.OwnerID != user {
		return r, shared.ErrMissing
	}
	if r.ActivityStatus != "ACTIVE" || r.ModerationStatus != "NORMAL" {
		return r, shared.ErrState
	}
	if _, err := s.Campus.RequireCampus(tx, user); err != nil {
		return r, err
	}
	if in.Version != r.Version {
		return r, shared.ErrVersion
	}
	if (in.Category != "" && in.Category != r.Category) || (in.JoinMode != "" && in.JoinMode != r.JoinMode) || len(in.Assets) > 3 ||
		len(in.Contacts) > 0 || in.DraftID != 0 {
		return r, shared.ErrInvalid
	}
	if err := in.RecruitmentFields.Validate(r.Category, r.CreatedAt, r.Deadline, shared.Now(), r.MemberCount); err != nil {
		return r, err
	}
	next := in.RecruitmentFields
	if next.Capacity > r.CapacityLimit {
		return r, shared.ErrInvalid
	}
	if r.RecruitStatus == "CLOSED" && !next.Deadline.Equal(r.Deadline) {
		return r, shared.ErrState
	}
	if err := s.syncQueue(tx, r, ""); err != nil {
		return r, err
	}
	if _, err := s.effectiveState(tx, &r, shared.Now()); err != nil {
		return r, err
	}
	if next.Capacity < next.ExternalCount+r.MemberCount+r.Reserved {
		return r, shared.Problem(409, "reserved_capacity")
	}
	rescheduled := !sameTime(r.StartAt, next.StartAt) || !sameTime(r.EndAt, next.EndAt) ||
		r.TimeType != next.TimeType || r.TimeNote != next.TimeNote || r.Weekday != next.Weekday || r.RepeatUntil != next.RepeatUntil
	if next.TimeType == "WEEKLY" && (r.TimeType != "WEEKLY" || !sameTime(r.StartAt, next.StartAt)) && !next.StartAt.After(shared.Now()) {
		return r, shared.Problem(422, "weekly_start_past")
	}
	termsChanged := rescheduled || r.Location != next.Location ||
		r.LocationType != next.LocationType || r.FeeType != next.FeeType || r.FeeNote != next.FeeNote ||
		r.Requirements != next.Requirements
	critical := termsChanged || r.Capacity != next.Capacity
	scopeChanged := r.Visibility != next.Visibility
	if (critical || scopeChanged) && !in.ConfirmChanges {
		return r, shared.Problem(409, "confirmation_required")
	}
	if !shared.Now().Before(r.Deadline) {
		if err := s.invalidateApplications(tx, r.ID, "deadline_passed", nil); err != nil {
			return r, err
		}
	}
	previous := r.RecruitmentFields
	r.RecruitmentFields = next
	r.Version++
	if in.Assets != nil {
		ids, err := shared.ParseIDs(in.Assets)
		if err != nil {
			return r, err
		}
		if err := s.Bindings.ReplaceAssets(tx, user, r.ID, assetdomain.AssetRecruitment, ids); err != nil {
			return r, err
		}
	}
	if err := tx.Save(&r).Error; err != nil {
		return r, err
	}
	if critical {
		if rescheduled {
			if err := s.plan(tx, r, &previous); err != nil {
				return r, err
			}
		}
		if err := s.invalidateApplications(tx, r.ID, "recruitment_changed", nil); err != nil {
			return r, err
		}
		kind := "RECRUITMENT_CHANGED"
		if rescheduled {
			kind = "ACTIVITY_RESCHEDULED"
		}
		if err := s.notifyMembers(tx, r, kind, r.ID); err != nil {
			return r, err
		}
	} else if scopeChanged {
		if err := s.invalidateApplications(tx, r.ID, "visibility_changed", func(a domain.Application) (bool, error) {
			i, err := s.Campus.Identity(tx, a.UserID)
			return !scopeAllows(r, i, shared.Now()), err
		}); err != nil {
			return r, err
		}
	}
	change := ""
	if termsChanged {
		change = "terms"
	}
	if err := s.syncQueue(tx, r, change); err != nil {
		return r, err
	}
	if _, err := s.effectiveState(tx, &r, shared.Now()); err != nil {
		return r, err
	}
	return r, nil
}

func (c Commands) StateRecruitment(user, id shared.ID, action string, version int, reason string) (domain.Recruitment, error) {
	s, tx := c.service, c.tx
	var r domain.Recruitment
	if err := storage.Lock(tx, &r, id); err != nil {
		return r, err
	}
	if r.OwnerID != user {
		return r, shared.ErrMissing
	}
	if (action == "end" && r.ActivityStatus == "ENDED") || (action == "cancel" && r.ActivityStatus == "CANCELLED") ||
		(action == "close" && r.RecruitStatus == "CLOSED") || (action == "pause" && r.RecruitStatus == "PAUSED") {
		return r, nil
	}
	if r.ActivityStatus != "ACTIVE" || ((action != "end" && action != "cancel") && r.ModerationStatus != "NORMAL") {
		return r, shared.ErrState
	}
	if version > 0 && version != r.Version {
		return r, shared.ErrVersion
	}
	if action == "resume" {
		if _, err := s.Campus.RequireCampus(tx, user); err != nil {
			return r, err
		}
	}
	if err := r.ChangeState(action, reason, shared.Now()); err != nil {
		return r, err
	}
	if shared.OneOf(action, "close", "end", "cancel") {
		if err := s.invalidateApplications(tx, r.ID, action, nil); err != nil {
			return r, err
		}

		if err := s.notifyMembers(tx, r, "RECRUITMENT_"+strings.ToUpper(action), r.ID); err != nil {
			return r, err
		}
		if r.ActivityStatus != "ACTIVE" {
			if err := endSchedule(tx, r); err != nil {
				return r, err
			}
			if err := tx.Model(&domain.Transfer{}).Where("recruitment_id=? AND status='PENDING'", r.ID).Update("status", "INVALIDATED").Error; err != nil {
				return r, err
			}
			if err := s.replaceContacts(tx, user, r.ID, nil); err != nil {
				return r, err
			}
		}
	}
	if err := tx.Save(&r).Error; err != nil {
		return r, err
	}
	if err := s.syncQueue(tx, r, ""); err != nil {
		return r, err
	}
	_, err := s.effectiveState(tx, &r, shared.Now())
	return r, err
}

func (s *Service) invalidateApplications(tx *gorm.DB, id shared.ID, reason string, match func(domain.Application) (bool, error)) error {
	if err := expireInvites(tx, "recruitment_id=?", id); err != nil {
		return err
	}
	var rows []domain.Application
	if err := tx.Where("recruitment_id=? AND status='PENDING'", id).Find(&rows).Error; err != nil {
		return err
	}
	for _, a := range rows {
		if match != nil {
			ok, err := match(a)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
		}
		if err := s.applicationResult(tx, a, "INVALIDATED", reason); err != nil {
			return err
		}
	}
	return nil
}
