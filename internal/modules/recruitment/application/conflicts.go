package application

import (
	"context"
	"time"

	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type Conflict struct {
	OtherID      shared.ID `json:"-"`
	OtherVersion int       `json:"-"`
	StartAt      time.Time `json:"start_at"`
	EndAt        time.Time `json:"end_at"`
	Title        string    `json:"title"`
	OtherStart   time.Time `json:"other_start"`
	OtherEnd     time.Time `json:"other_end"`
}

// Private to the prospective student. An adjacent end/start boundary is free.
func scheduleConflicts(db *gorm.DB, user, id shared.ID) ([]Conflict, error) {
	rows := make([]Conflict, 0)
	now := shared.Now()
	err := db.Raw(`SELECT t.start_at,t.end_at,r.title,o.start_at AS other_start,o.end_at AS other_end,o.id AS other_id,o.version AS other_version
 FROM occurrences t
 JOIN memberships m ON m.user_id=? AND m.left_at IS NULL AND m.recruitment_id<>t.recruitment_id
 JOIN recruitments r ON r.id=m.recruitment_id AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL'
 JOIN occurrences o ON o.recruitment_id=r.id AND o.status='SCHEDULED' AND o.end_at>? AND o.start_at<t.end_at AND t.start_at<o.end_at
 WHERE t.recruitment_id=? AND t.status='SCHEDULED' AND t.end_at>?
 AND NOT EXISTS(SELECT 1 FROM attendances a JOIN memberships joined ON joined.id=a.membership_id
  WHERE joined.user_id=m.user_id AND joined.left_at IS NULL AND a.occurrence_id=t.id AND a.schedule_version=t.version AND a.status='LEAVE')
 AND NOT EXISTS(SELECT 1 FROM attendances a WHERE a.membership_id=m.id AND a.occurrence_id=o.id AND a.schedule_version=o.version AND a.status='LEAVE')
 ORDER BY t.start_at,o.start_at,o.id`, user, now, id, now).Scan(&rows).Error
	return rows, err
}

func (s *Service) Conflicts(ctx context.Context, user, id shared.ID) ([]Conflict, error) {
	db := s.DB.WithContext(ctx)
	r, _, err := s.Readable(db, user, id)
	if err != nil {
		return nil, err
	}
	if r.ActivityStatus != "ACTIVE" {
		return nil, shared.ErrMissing
	}
	return scheduleConflicts(db, user, id)
}

func acknowledgeOverlap(tx *gorm.DB, user, id shared.ID, confirmed bool) error {
	if confirmed {
		return nil
	}
	rows, err := scheduleConflicts(tx, user, id)
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		return shared.Problem(409, "schedule_conflict")
	}
	return nil
}
