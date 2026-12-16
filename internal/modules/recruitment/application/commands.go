package application

import (
	"context"
	"encoding/json"

	accountdomain "csu-teamup/internal/modules/account/domain"
	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) notifyMembers(tx *gorm.DB, r domain.Recruitment, kind string, ref shared.ID) error {
	var members []shared.ID
	if err := tx.Model(&domain.Membership{}).Where("recruitment_id = ? AND left_at IS NULL", r.ID).Pluck("user_id", &members).Error; err != nil {
		return err
	}
	for _, id := range members {
		if id == r.OwnerID && shared.OneOf(kind, "RECRUITMENT_CHANGED", "ACTIVITY_RESCHEDULED", "RECRUITMENT_CANCEL", "OCCURRENCE_CHANGED", "OCCURRENCE_CANCELLED", "OCCURRENCE_MOVED", "OCCURRENCE_NOTE") {
			continue
		}
		if err := s.Notification.Notify(tx, id, kind, ref, r.ID); err != nil {
			return err
		}
	}
	return nil
}

// Commands holds the transaction shared by recruitment mutations and their idempotency record.
type Commands struct {
	service *Service
	tx      *gorm.DB
}

func (s *Service) Command(ctx context.Context, actor accountdomain.Principal, action, key string, input any, run func(Commands) (any, error)) (json.RawMessage, error) {
	if len(key) > 128 {
		return nil, shared.ErrInvalid
	}
	var result json.RawMessage
	var rejection error
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.TeamWriteLock).Error; err != nil {
			return err
		}
		if err := s.Account.RequireSession(tx, actor); err != nil {
			return err
		}
		var record domain.Idempotency
		if key != "" {
			payload, err := json.Marshal(input)
			if err != nil {
				return err
			}
			who := actor.Realm + ":" + shared.Number(actor.ID)
			record = domain.Idempotency{Actor: who, Action: action, Key: key, Digest: s.Cipher.Digest(string(payload))}
			write := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&record)
			if write.Error != nil {
				return write.Error
			}
			if write.RowsAffected == 0 {
				var previous domain.Idempotency
				if err := tx.Take(&previous, "actor = ? AND action = ? AND key = ?", who, action, key).Error; err != nil {
					return err
				}
				if previous.Digest != record.Digest {
					return shared.Problem(409, "idempotency_conflict")
				}
				result = previous.Response
				return nil
			}
		}
		value, err := run(Commands{service: s, tx: tx})
		if err == errQueuePriority {
			rejection = shared.ErrFull
			if key != "" {
				return tx.Delete(&record).Error
			}
			return nil
		}
		if err != nil {
			return err
		}
		result, err = json.Marshal(value)
		if err != nil || key == "" {
			return err
		}
		return tx.Model(&record).Update("response", result).Error
	})
	if err == nil && rejection != nil {
		return nil, rejection
	}
	return result, err
}
