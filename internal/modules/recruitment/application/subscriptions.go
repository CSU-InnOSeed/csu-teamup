package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SubscriptionInput struct {
	Upgrade       bool `json:"upgrade"`
	ConfirmUpdate bool `json:"confirm_update"`
	domain.FilterFields
	Name    string `json:"name"`
	Paused  bool   `json:"paused"`
	Version int    `json:"version"`
}

type SubscriptionView struct {
	domain.Subscription
	NeedsUpdate bool `json:"needs_update"`
	Existing    bool `json:"existing,omitempty"`
}

// An invalid school or campus never widens a personal subscription.
func validFilter(db *gorm.DB, user shared.ID, f domain.FilterFields) (bool, error) {
	if day, err := time.ParseInLocation(time.DateOnly, f.TimeFilter, shared.Shanghai()); err == nil && !day.AddDate(0, 0, 1).After(shared.Now()) {
		return false, nil
	}
	var ok bool
	err := db.Raw(`SELECT
 (?::bigint=0 OR EXISTS(SELECT 1 FROM active_students i JOIN schools s ON i.school_id=s.id AND s.enabled WHERE i.user_id=? AND i.school_id=?)) AND
 (?::bigint=0 OR EXISTS(SELECT 1 FROM campuses p JOIN cities c ON c.id=p.city_id AND c.enabled WHERE p.id=? AND p.school_id=? AND p.enabled)) AND
 (?::bigint=0 OR EXISTS(SELECT 1 FROM cities WHERE id=? AND enabled)) AND
 (?='' OR EXISTS(SELECT 1 FROM categories WHERE code=? AND enabled))`, int64(f.SchoolID), user, f.SchoolID, int64(f.CampusID), f.CampusID, f.SchoolID, int64(f.CityID), f.CityID, f.Category, f.Category).Scan(&ok).Error
	return ok, err
}

func (s *Service) Subscriptions(ctx context.Context, user shared.ID, focus shared.ID, l, o int) ([]SubscriptionView, error) {
	db := s.DB.WithContext(ctx)
	q := db.Where("user_id=?", user)
	if focus != 0 {
		q = q.Where("id=?", focus)
		o = 0
	}
	var rows []domain.Subscription
	if err := q.Order("created_at DESC,id DESC").Limit(l).Offset(o).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]SubscriptionView, 0, len(rows))
	for _, sub := range rows {
		ok, err := validFilter(db, user, sub.FilterFields)
		if err != nil {
			return nil, err
		}
		out = append(out, SubscriptionView{Subscription: sub, NeedsUpdate: sub.ReviewRequired || !ok})
	}
	return out, nil
}

func (c Commands) WriteSubscription(user, id shared.ID, in SubscriptionInput, remove bool) (SubscriptionView, error) {
	tx, s := c.tx, c.service
	var sub domain.Subscription
	var v SubscriptionView
	if _, err := s.Account.LockUserStatus(tx, user); err != nil {
		return v, err
	}
	if id != 0 {
		if err := storage.Lock(tx, &sub, id); err != nil {
			return v, err
		}
		if sub.UserID != user {
			return v, shared.ErrMissing
		}
		if sub.Version != in.Version {
			return v, shared.ErrVersion
		}
		if remove {
			if err := tx.Delete(&domain.SubscriptionMatch{}, "subscription_id=?", id).Error; err != nil {
				return v, err
			}
			return v, tx.Delete(&sub).Error
		}
	}
	in.Name = strings.TrimSpace(in.Name)
	if !shared.ValidLength(in.Name, 1, 40) {
		return v, shared.Problem(422, "invalid_subscription_name")
	}
	if err := in.Normalize(); err != nil {
		return v, err
	}
	valid, err := validFilter(tx, user, in.FilterFields)
	if err != nil {
		return v, err
	}
	// A pause may leave unusable conditions in place. Only the editor's explicit
	// confirmation can resume matching once the scope becomes usable again.
	needsUpdate := !valid || sub.ReviewRequired && !in.ConfirmUpdate
	if needsUpdate && !(id != 0 && in.Paused && !in.ConfirmUpdate && in.FilterFields == sub.FilterFields) {
		return v, shared.Problem(409, "subscription_needs_update")
	}
	if id == 0 || in.Upgrade || in.Seeking {
		sub.MatchVersion = 2
	}
	if sub.MatchVersion == 1 && (in.Evening || in.FeeType != "" || !shared.OneOf(in.TimeFilter, "", "today", "week", "recurring")) {
		return v, shared.Problem(409, "subscription_needs_update")
	}
	key, err := in.SubscriptionKey(sub.MatchVersion)
	if err != nil {
		return v, err
	}
	fingerprint := s.Cipher.Digest(string(key))
	var existing domain.Subscription
	err = tx.Take(&existing, "user_id=? AND fingerprint=? AND id<>?", user, fingerprint, id).Error
	if err == nil {
		return SubscriptionView{Subscription: existing, NeedsUpdate: existing.ReviewRequired || !valid, Existing: true}, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return v, err
	}
	if id == 0 {
		sub.ID, sub.UserID, sub.CreatedAt = s.ID(), user, shared.Now()
	}
	sub.Name, sub.FilterFields, sub.Paused = in.Name, in.FilterFields, in.Paused
	sub.ReviewRequired = needsUpdate
	sub.Fingerprint = fingerprint
	sub.Version++
	if err := tx.Save(&sub).Error; err != nil {
		return v, err
	}
	return SubscriptionView{Subscription: sub, NeedsUpdate: needsUpdate}, nil
}

func (s *Service) matches(tx *gorm.DB, sub domain.Subscription, team shared.ID, at time.Time) (bool, error) {
	valid, err := validFilter(tx, sub.UserID, sub.FilterFields)
	if !valid || err != nil {
		return false, err
	}
	i, err := s.Campus.Identity(tx, sub.UserID)
	if err != nil {
		return false, err
	}
	f := sub.FilterFields
	q, err := browseQuery(tx, Browse{User: sub.UserID, School: f.SchoolID, Campus: f.CampusID, City: f.CityID, Keyword: f.Keyword, Category: f.Category, Seeking: f.Seeking, Location: f.LocationType, Time: f.TimeFilter, Mode: f.JoinMode, IncludeFull: f.IncludeFull, Fee: f.FeeType, StartAfter: f.StartAfter, Evening: f.Evening, Legacy: sub.MatchVersion == 1}, i, at)
	if err != nil {
		return false, err
	}
	var total int64
	err = q.Where("id=? AND owner_id<>? AND NOT EXISTS(SELECT 1 FROM memberships m WHERE m.recruitment_id=recruitments.id AND m.user_id=? AND (m.left_at IS NULL OR m.removed))", team, sub.UserID, sub.UserID).Count(&total).Error
	return total > 0, err
}

// Called exactly once from Publish, never from edits, renewals or the jobs loop.
// Persist each matching source so removing one overlapping subscription does
// not prevent delivery for another still active source.
func (s *Service) newMatches(tx *gorm.DB, r domain.Recruitment) error {
	var rows []domain.Subscription
	if err := tx.Where(`NOT paused AND NOT review_required AND user_id<>? AND updated_at<=?
 AND (school_id=0 OR school_id=?) AND (campus_id=0 OR campus_id=?) AND (city_id=0 OR city_id=?)
 AND (category='' OR category=?) AND (location_type='' OR location_type=?) AND (join_mode='' OR join_mode=?)
 AND EXISTS(SELECT 1 FROM users u WHERE u.id=subscriptions.user_id AND u.status='ACTIVE')`,
		r.OwnerID, r.CreatedAt, r.SchoolID, r.CampusID, r.CityID, r.Category, r.LocationType, r.JoinMode).Order("user_id,id").Find(&rows).Error; err != nil {
		return err
	}
	sent := map[shared.ID]bool{}
	for _, sub := range rows {
		ok, err := s.matches(tx, sub, r.ID, r.CreatedAt)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		link := domain.SubscriptionMatch{UserID: sub.UserID, SubscriptionID: sub.ID, RecruitmentID: r.ID, Version: sub.Version, CreatedAt: shared.Now()}
		insert := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&link)
		if insert.Error != nil {
			return insert.Error
		}
		if insert.RowsAffected == 0 || sent[sub.UserID] {
			continue
		}
		if err := s.Notification.Notify(tx, sub.UserID, "SUBSCRIPTION_MATCH", r.ID, r.ID); err != nil {
			return err
		}
		sent[sub.UserID] = true
	}
	return nil
}

func (s *Service) validMatch(tx *gorm.DB, user, team shared.ID, now time.Time) (bool, error) {
	var sources []domain.Subscription
	err := tx.Joins("JOIN subscription_matches m ON m.subscription_id=subscriptions.id AND m.version=subscriptions.version").
		Where("m.user_id=? AND m.recruitment_id=? AND NOT subscriptions.paused AND NOT subscriptions.review_required", user, team).Find(&sources).Error
	if err != nil {
		return false, err
	}
	for _, sub := range sources {
		if ok, err := s.matches(tx, sub, team, now); err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}
