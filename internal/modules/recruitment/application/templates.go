package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type TemplateView struct {
	domain.RecruitmentTemplate
	Fields domain.TemplateFields `json:"payload"`
}
type TemplateInput struct {
	Version int           `json:"version"`
	Name    string        `json:"name"`
	Payload *RecruitInput `json:"payload,omitempty"`
}

func (s *Service) Reuse(ctx context.Context, user, id shared.ID) (domain.TemplateFields, error) {
	var r domain.Recruitment
	err := s.DB.WithContext(ctx).Take(&r, "id=? AND owner_id=? AND moderation_status='NORMAL'", id, user).Error
	if err != nil {
		return domain.TemplateFields{}, storage.Missing(err)
	}
	return domain.Reusable(r.RecruitmentFields, r.Category, r.JoinMode), nil
}
func (s *Service) templateView(row domain.RecruitmentTemplate) (TemplateView, error) {
	v := TemplateView{RecruitmentTemplate: row}
	jsonBytes, err := s.Cipher.Open(row.Payload)
	if err != nil {
		return v, err
	}
	err = json.Unmarshal(jsonBytes, &v.Fields)
	if v.Fields.Category == "INTEREST" {
		v.Fields.Category = "OTHER"
	}
	return v, err
}
func (s *Service) Templates(ctx context.Context, user shared.ID) ([]TemplateView, error) {
	var rows []domain.RecruitmentTemplate
	if err := s.DB.WithContext(ctx).Where("user_id=?", user).Order("updated_at DESC,id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]TemplateView, 0, len(rows))
	for _, row := range rows {
		view, err := s.templateView(row)
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *Service) WriteTemplate(ctx context.Context, user, id shared.ID, in TemplateInput, remove bool) (TemplateView, error) {
	var row domain.RecruitmentTemplate
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		status, err := s.Account.LockUserStatus(tx, user)
		if err != nil {
			return err
		}
		if status != "ACTIVE" {
			return shared.ErrForbidden
		}
		if id != 0 {
			if err := tx.Take(&row, "id=? AND user_id=?", id, user).Error; err != nil {
				return storage.Missing(err)
			}
			if row.Version != in.Version {
				return shared.ErrVersion
			}
			if remove {
				return tx.Delete(&row).Error
			}
		} else if remove || in.Payload == nil {
			return shared.ErrInvalid
		}
		name := strings.TrimSpace(in.Name)
		if !shared.ValidLength(name, 1, 30) {
			return shared.ErrInvalid
		}
		var count int64
		if err := tx.Model(&domain.RecruitmentTemplate{}).Where("user_id=? AND name=? AND id<>?", user, name, id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return shared.Problem(409, "template_name_taken")
		}
		if id == 0 {
			if err := tx.Model(&domain.RecruitmentTemplate{}).Where("user_id=?", user).Count(&count).Error; err != nil {
				return err
			}
			if count >= 20 {
				return shared.Problem(409, "template_limit")
			}
			row = domain.RecruitmentTemplate{ID: s.ID(), UserID: user}
		}
		row.Name = name
		if in.Payload != nil {
			p := in.Payload
			fields := domain.Reusable(p.RecruitmentFields, p.Category, p.JoinMode)
			data, err := json.Marshal(fields)
			if err != nil {
				return err
			}
			if len(data) > 32*1024 {
				return shared.ErrInvalid
			}
			row.Payload, err = s.Cipher.Seal(data)
			if err != nil {
				return err
			}
		}
		row.Version++
		if id == 0 {
			return tx.Create(&row).Error
		}
		return tx.Save(&row).Error
	})
	if err != nil || remove {
		return TemplateView{}, err
	}
	return s.templateView(row)
}

// Preview validates the same inputs as Publish. It never inserts a recruitment,
// binds an upload, consumes a draft or notifies another person.
func (s *Service) Preview(ctx context.Context, user shared.ID, in RecruitInput) (*TeamSummary, error) {
	var preview *TeamSummary
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.TeamWriteLock).Error; err != nil {
			return err
		}
		team, err := s.prepareRecruitment(tx, user, in)
		if err != nil {
			if errors.Is(err, shared.ErrMissing) {
				return shared.Problem(422, "category_unavailable")
			}
			return err
		}
		_, _, err = s.prepareContacts(0, in.Contacts)
		if err != nil {
			return err
		}
		preview = summary(team, "OPEN")
		return nil
	})
	return preview, err
}
