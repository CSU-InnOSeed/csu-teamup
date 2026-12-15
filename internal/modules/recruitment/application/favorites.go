package application

import (
	"context"
	"errors"
	"time"

	notify "csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FavoriteInput struct {
	domain.FavoriteSettings
	Version int `json:"version"`
}

type FavoriteView struct {
	domain.Favorite
	Team *TeamSummary `json:"team,omitempty"`
}

func (s *Service) Favorites(ctx context.Context, user shared.ID, open bool, l, o int) ([]FavoriteView, error) {
	db := s.DB.WithContext(ctx)
	q := db.Model(&domain.Favorite{}).Where("user_id=?", user)
	if open {
		i, err := s.Campus.Identity(db, user)
		if err != nil {
			return nil, err
		}
		visible, err := browseQuery(db, Browse{User: user}, i, shared.Now())
		if err != nil {
			return nil, err
		}
		q = q.Where("recruitment_id IN (?)", visible.Select("id")).Where(`NOT EXISTS(SELECT 1 FROM memberships m WHERE m.recruitment_id=favorites.recruitment_id AND m.user_id=? AND (m.left_at IS NULL OR m.removed))
  AND NOT EXISTS(SELECT 1 FROM applications a WHERE a.recruitment_id=favorites.recruitment_id AND a.user_id=? AND a.status='REJECTED')`, user, user)
	}
	var rows []domain.Favorite
	if err := q.Order("created_at DESC,recruitment_id DESC").Limit(l).Offset(o).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]FavoriteView, 0, len(rows))
	for _, f := range rows {
		v := FavoriteView{Favorite: f}
		r, _, err := s.Readable(db, user, f.RecruitmentID)
		if err == nil {
			state, err := s.effectiveState(db, &r, shared.Now())
			if err != nil {
				return nil, err
			}
			v.Team = summary(r, state)
		} else if !errors.Is(err, shared.ErrMissing) {
			return nil, err
		}
		if v.Team != nil || !open {
			out = append(out, v)
		}
	}
	return out, nil
}

func scheduleFavorite(f *domain.Favorite, deadline, now time.Time) {
	f.DueAt = nil
	due := deadline.Add(-24 * time.Hour)
	if f.DeadlineEnabled && now.Before(due) {
		f.DueAt = &due
	}
}

func (c Commands) SaveFavorite(user, id shared.ID, method string, in FavoriteInput) (domain.Favorite, error) {
	tx, s := c.tx, c.service
	var r domain.Recruitment
	var f domain.Favorite
	err := storage.Lock(tx, &r, id)
	if err != nil && !(method == "DELETE" && errors.Is(err, shared.ErrMissing)) {
		return f, err
	}
	if method == "DELETE" {
		if err := tx.Delete(&domain.Favorite{}, "user_id=? AND recruitment_id=?", user, id).Error; err != nil {
			return f, err
		}
		return f, skipFavoriteMail(tx, user, id)
	}
	if _, _, err := s.Readable(tx, user, id); err != nil {
		return f, err
	}
	err = tx.Take(&f, "user_id=? AND recruitment_id=?", user, id).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return f, err
	}
	now := shared.Now()
	if method == "PUT" {
		if err == nil {
			return f, nil
		}
		if r.ActivityStatus != "ACTIVE" {
			return f, shared.ErrState
		}
		state, err := s.effectiveState(tx, &r, now)
		if err != nil {
			return f, err
		}
		f = domain.Favorite{UserID: user, RecruitmentID: id, Version: 1, LastState: state, LastRemaining: r.Remaining(), CreatedAt: now,
			FavoriteSettings: domain.FavoriteSettings{DeadlineEnabled: true, LowEnabled: true, OpenEnabled: true}}
		scheduleFavorite(&f, r.Deadline, now)
		return f, tx.Create(&f).Error
	}
	if err != nil {
		return f, storage.Missing(err)
	}
	if f.Version != in.Version {
		return f, shared.ErrVersion
	}
	deadlineChanged := f.DeadlineEnabled != in.DeadlineEnabled
	f.FavoriteSettings = in.FavoriteSettings
	f.Version++
	if deadlineChanged {
		scheduleFavorite(&f, r.Deadline, now)
	}
	for kind, enabled := range map[string]bool{"FAVORITE_LOW": f.LowEnabled, "FAVORITE_OPEN": f.OpenEnabled, "FAVORITE_DEADLINE": f.DeadlineEnabled} {
		if !enabled {
			if err := skipFavoriteMail(tx.Where("kind=?", kind), user, id); err != nil {
				return f, err
			}
		}
	}
	return f, tx.Save(&f).Error
}

func skipFavoriteMail(tx *gorm.DB, user, id shared.ID) error {
	return tx.Model(&notify.MailTask{}).Where("user_id=? AND recruitment_id=? AND kind IN ('FAVORITE_LOW','FAVORITE_OPEN','FAVORITE_DEADLINE') AND status IN ('QUEUED','RETRY')", user, id).Updates(map[string]any{"status": "SKIPPED", "reason": "unsubscribed"}).Error
}

func (s *Service) canFollow(tx *gorm.DB, user shared.ID, r domain.Recruitment) (bool, error) {
	if user == r.OwnerID || r.ModerationStatus != "NORMAL" || r.ActivityStatus != "ACTIVE" {
		return false, nil
	}
	var ok bool
	err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM users WHERE id=? AND status='ACTIVE')
 AND NOT EXISTS(SELECT 1 FROM memberships m WHERE m.recruitment_id=? AND m.user_id=? AND (m.left_at IS NULL OR m.removed))
 AND NOT EXISTS(SELECT 1 FROM applications a WHERE a.recruitment_id=? AND a.user_id=? AND a.status='REJECTED')`, user, r.ID, user, r.ID, user).Scan(&ok).Error
	if err != nil || !ok {
		return false, err
	}
	i, err := s.Campus.Identity(tx, user)
	return scopeAllows(r, i, shared.Now()), err
}

func (s *Service) favoriteEvent(tx *gorm.DB, r domain.Recruitment, f domain.Favorite, kind string, t time.Time) error {
	ok, err := s.canFollow(tx, f.UserID, r)
	if err != nil || !ok {
		return err
	}
	window := "capacity:" + t.In(shared.Shanghai()).Format("2006-01-02")
	if kind == "FAVORITE_DEADLINE" {
		window = "deadline:" + r.Deadline.UTC().Format(time.RFC3339Nano)
	}
	e := domain.FavoriteEvent{ID: s.ID(), UserID: f.UserID, RecruitmentID: r.ID, Window: window, Kind: kind, CreatedAt: t}
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&e)
	if res.Error != nil || res.RowsAffected == 0 {
		return res.Error
	}
	return s.Notification.Notify(tx, f.UserID, kind, e.ID, r.ID)
}

// Caller holds the team lock and has already allocated any priority seats.
func (s *Service) refreshFavorites(tx *gorm.DB, r domain.Recruitment) error {
	var rows []domain.Favorite
	if err := tx.Where("recruitment_id=?", r.ID).Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	t := shared.Now()
	state, err := s.effectiveState(tx, &r, t)
	if err != nil {
		return err
	}
	left := r.Remaining()
	for _, f := range rows {
		if kind := f.CapacityEvent(state, left); kind != "" {
			if err := s.favoriteEvent(tx, r, f, kind, t); err != nil {
				return err
			}
		}
		before := f.DueAt
		if !shared.OneOf(state, "OPEN", "PAUSED", "FULL") {
			f.DueAt = nil
		} else if f.DueAt != nil && !r.Deadline.Equal(f.DueAt.Add(24*time.Hour)) || f.DueAt == nil && r.Deadline.After(t.Add(24*time.Hour)) {
			scheduleFavorite(&f, r.Deadline, t)
		}
		if f.LastState != state || f.LastRemaining != left || !sameTime(before, f.DueAt) {
			if err := tx.Model(&f).Updates(map[string]any{"last_state": state, "last_remaining": left, "due_at": f.DueAt}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) MaintainFavorites(db *gorm.DB, t time.Time) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.TeamWriteLock).Error; err != nil {
			return err
		}
		var teams []domain.Recruitment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("EXISTS(SELECT 1 FROM favorites f WHERE f.recruitment_id=recruitments.id AND f.due_at<=?)", t).Order("id").Limit(100).Find(&teams).Error; err != nil {
			return err
		}
		for _, r := range teams {
			state, err := s.effectiveState(tx, &r, t)
			if err != nil {
				return err
			}
			var due []domain.Favorite
			if err := tx.Where("recruitment_id=? AND due_at<=?", r.ID, t).Find(&due).Error; err != nil {
				return err
			}
			for _, f := range due {
				if err := tx.Model(&domain.Favorite{}).Where("user_id=? AND recruitment_id=?", f.UserID, r.ID).Update("due_at", nil).Error; err != nil {
					return err
				}
				if state != "OPEN" || !f.DeadlineEnabled || f.DueAt == nil || t.Sub(*f.DueAt) > 2*time.Minute || !f.DueAt.Add(24*time.Hour).Equal(r.Deadline) {
					continue
				}
				if err := s.favoriteEvent(tx, r, f, "FAVORITE_DEADLINE", t); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *Service) validFavoriteMail(tx *gorm.DB, j notify.MailTask, now time.Time) (bool, error) {
	var f domain.Favorite
	var e domain.FavoriteEvent
	var r domain.Recruitment
	if err := tx.Take(&f, "user_id=? AND recruitment_id=?", j.UserID, j.RecruitmentID).Error; err != nil {
		return false, ignoreAbsent(err)
	}
	if err := tx.Take(&e, "id=? AND user_id=? AND recruitment_id=?", j.Reference, j.UserID, j.RecruitmentID).Error; err != nil {
		return false, ignoreAbsent(err)
	}
	if err := tx.Take(&r, "id=?", j.RecruitmentID).Error; err != nil {
		return false, ignoreAbsent(err)
	}
	state, err := s.effectiveState(tx, &r, now)
	if err != nil || state != "OPEN" || e.CreatedAt.Before(f.CreatedAt) {
		return false, err
	}
	if j.Kind == "FAVORITE_OPEN" && !f.OpenEnabled || j.Kind == "FAVORITE_LOW" && (!f.LowEnabled || r.Remaining() != 1) ||
		j.Kind == "FAVORITE_DEADLINE" && (!f.DeadlineEnabled || e.Window != "deadline:"+r.Deadline.UTC().Format(time.RFC3339Nano)) {
		return false, nil
	}
	return s.canFollow(tx, j.UserID, r)
}

func ignoreAbsent(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	return err
}
