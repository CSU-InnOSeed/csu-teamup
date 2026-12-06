package application

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"csu-teamup/internal/modules/campus/domain"
	recruitmentdomain "csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) Categories(ctx context.Context, admin bool) ([]domain.Category, error) {
	db := s.DB.WithContext(ctx)
	var rows []domain.Category
	if !admin {
		ctxKey := "teamup:dictionary:categories"
		cache, err := s.Redis.Get(ctx, ctxKey)
		if err == nil && cache != "" && json.Unmarshal([]byte(cache), &rows) == nil {
			return rows, nil
		}
		db = db.Where("enabled")
	}
	err := db.Order("code").Find(&rows).Error
	if err == nil && !admin {
		if bytes, marshalErr := json.Marshal(rows); marshalErr == nil {
			_ = s.Redis.Set(ctx, "teamup:dictionary:categories", string(bytes), 30)
		}
	}
	return rows, err
}

func (s *Service) Schools(ctx context.Context, admin bool, keyword string, limit, offset int) ([]domain.School, error) {
	q := s.DB.WithContext(ctx)
	if !admin {
		q = q.Where("enabled")
	}
	if keyword != "" {
		if !shared.ValidLength(keyword, 1, 50) {
			return nil, shared.ErrInvalid
		}
		q = q.Where("POSITION(LOWER(?) IN LOWER(name)) > 0", keyword)
	}
	var rows []domain.School
	err := q.Order("name,id").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

func (s *Service) Campuses(ctx context.Context, school shared.ID, admin bool) ([]domain.Campus, error) {
	q := s.DB.WithContext(ctx).Model(&domain.Campus{}).Select("campuses.*").Where("campuses.school_id=?", school)
	if !admin {
		q = q.Joins("JOIN schools ON schools.id=campuses.school_id").Joins("JOIN cities ON cities.id=campuses.city_id").
			Where("campuses.enabled AND schools.enabled AND cities.enabled")
	}
	var rows []domain.Campus
	err := q.Order("campuses.name,campuses.id").Find(&rows).Error
	return rows, err
}

func (s *Service) Cities(ctx context.Context, admin bool, limit, offset int) ([]domain.City, error) {
	q := s.DB.WithContext(ctx)
	if !admin {
		q = q.Where("enabled")
	}
	var rows []domain.City
	err := q.Order("name,id").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

type DictionaryInput struct {
	Name              string    `json:"name"`
	School            shared.ID `json:"school_id,string"`
	City              shared.ID `json:"city_id,string"`
	Enabled           bool      `json:"enabled"`
	ConfirmCityChange bool      `json:"confirm_city_change"`
}

func (s *Service) WriteDictionary(ctx context.Context, admin, id shared.ID, resource, code string, in DictionaryInput) (any, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !shared.ValidLength(in.Name, 1, 100) {
		return nil, shared.ErrInvalid
	}
	var result any
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		object := id
		if object == 0 && resource != "categories" {
			object = s.ID()
		}
		switch resource {
		case "schools":
			row := domain.School{ID: object, Name: in.Name, Enabled: in.Enabled}
			if err := writeDictionary(tx, id, &row); err != nil {
				return err
			}
			result = row
		case "cities":
			row := domain.City{ID: object, Name: in.Name, Enabled: in.Enabled}
			if err := writeDictionary(tx, id, &row); err != nil {
				return err
			}
			result = row
		case "campuses":
			row := domain.Campus{ID: object, SchoolID: in.School, CityID: in.City, Name: in.Name, Enabled: in.Enabled}
			if id != 0 {
				var old domain.Campus
				if err := storage.Lock(tx, &old, id); err != nil {
					return err
				}
				if old.SchoolID != row.SchoolID {
					return shared.ErrInvalid
				}
				if old.CityID != row.CityID && !in.ConfirmCityChange {
					return shared.Problem(409, "city_change_confirmation_required")
				}
			}
			if err := writeDictionary(tx, id, &row); err != nil {
				return err
			}
			result = row
		case "categories":
			var row domain.Category
			if err := tx.First(&row, "code=?", code).Error; err != nil {
				return storage.Missing(err)
			}
			row.Name = in.Name
			row.Enabled = in.Enabled
			if err := tx.Save(&row).Error; err != nil {
				return err
			}
			result = row
		default:
			return shared.ErrInvalid
		}
		return s.Governance.Audit(tx, admin, "dictionary_"+resource, object, code)
	})
	if err == nil && resource == "categories" {
		_ = s.Redis.Delete(ctx, "teamup:dictionary:categories")
	}
	return result, err
}

func writeDictionary(tx *gorm.DB, id shared.ID, row any) error {
	if id == 0 {
		return tx.Create(row).Error
	}
	result := tx.Model(row).Select("*").Updates(row)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return shared.ErrMissing
	}
	return nil
}

func (s *Service) CampusImpact(ctx context.Context, id shared.ID) (map[string]int64, error) {
	var identities, recruitments int64
	db := s.DB.WithContext(ctx)
	if err := db.Model(&domain.Identity{}).Where("campus_id=? AND revoked_at IS NULL AND valid_until>?", id, shared.Now()).Count(&identities).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&recruitmentdomain.Recruitment{}).Where("campus_id=?", id).Count(&recruitments).Error; err != nil {
		return nil, err
	}
	return map[string]int64{"active_identity_snapshots": identities, "recruitment_snapshots": recruitments}, nil
}

type SuggestionInput struct {
	School string `json:"school"`
	Campus string `json:"campus"`
	City   string `json:"city"`
}

func (s *Service) SuggestSchool(ctx context.Context, user shared.ID, in SuggestionInput) (domain.SchoolSuggestion, error) {
	if !shared.ValidLength(strings.TrimSpace(in.School), 1, 100) || !shared.ValidLength(strings.TrimSpace(in.Campus), 0, 100) || !shared.ValidLength(strings.TrimSpace(in.City), 1, 100) {
		return domain.SchoolSuggestion{}, shared.ErrInvalid
	}
	if err := s.Limiter.Limit(ctx, "suggestion:"+shared.Number(user), 24*time.Hour, 10); err != nil {
		return domain.SchoolSuggestion{}, err
	}
	row := domain.SchoolSuggestion{ID: s.ID(), UserID: user, School: in.School, Campus: in.Campus, City: in.City, Status: "OPEN"}
	return row, s.DB.WithContext(ctx).Create(&row).Error
}

func (s *Service) Suggestions(ctx context.Context, limit, offset int) ([]domain.SchoolSuggestion, error) {
	rows := make([]domain.SchoolSuggestion, 0)
	err := s.DB.WithContext(ctx).Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

func (s *Service) ResolveSuggestion(ctx context.Context, admin, id shared.ID, resolution string) error {
	if !shared.ValidLength(strings.TrimSpace(resolution), 1, 300) {
		return shared.ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var r domain.SchoolSuggestion
		if err := storage.Lock(tx, &r, id); err != nil {
			return err
		}
		if r.Status != "OPEN" {
			return shared.ErrState
		}
		if err := tx.Model(&r).Updates(map[string]any{"status": "RESOLVED", "resolution": resolution}).Error; err != nil {
			return err
		}
		if err := s.Governance.Audit(tx, admin, "school_suggestion_resolved", id, ""); err != nil {
			return err
		}
		return s.Notification.Notify(tx, r.UserID, "SCHOOL_SUGGESTION_RESOLVED", id, 0)
	})
}
