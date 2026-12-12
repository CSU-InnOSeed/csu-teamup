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
	in.School, in.Campus, in.City = strings.TrimSpace(in.School), strings.TrimSpace(in.Campus), strings.TrimSpace(in.City)
	if !shared.ValidLength(in.School, 1, 100) || !shared.ValidLength(in.Campus, 0, 100) || !shared.ValidLength(in.City, 1, 100) {
		return domain.SchoolSuggestion{}, shared.ErrInvalid
	}
	if err := s.Limiter.Limit(ctx, "suggestion:"+shared.Number(user), 24*time.Hour, 10); err != nil {
		return domain.SchoolSuggestion{}, err
	}
	row := domain.SchoolSuggestion{ID: s.ID(), UserID: user, School: in.School, Campus: in.Campus, City: in.City, Status: "OPEN"}
	return row, s.DB.WithContext(ctx).Create(&row).Error
}

func (s *Service) MySuggestion(ctx context.Context, user, id shared.ID) (domain.SchoolSuggestion, error) {
	var row domain.SchoolSuggestion
	err := s.DB.WithContext(ctx).Take(&row, "id=? AND user_id=?", id, user).Error
	return row, storage.Missing(err)
}

func (s *Service) Suggestions(ctx context.Context, status string, limit, offset int) ([]domain.SchoolSuggestion, error) {
	q := s.DB.WithContext(ctx)
	if status != "" {
		if !shared.OneOf(status, "OPEN", "RESOLVED") {
			return nil, shared.ErrInvalid
		}
		q = q.Where("status=?", status)
	}
	rows := make([]domain.SchoolSuggestion, 0)
	err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

type SuggestionDecision struct {
	Resolution string           `json:"resolution"`
	Mapping    *SuggestionInput `json:"mapping"`
}

func (s *Service) ResolveSuggestion(ctx context.Context, admin, id shared.ID, in SuggestionDecision) error {
	resolution := strings.TrimSpace(in.Resolution)
	if in.Mapping != nil {
		m := in.Mapping
		m.School, m.Campus, m.City = strings.TrimSpace(m.School), strings.TrimSpace(m.Campus), strings.TrimSpace(m.City)
		if !shared.ValidLength(m.School, 1, 100) || !shared.ValidLength(m.Campus, 1, 100) || !shared.ValidLength(m.City, 1, 100) || resolution != "" {
			return shared.ErrInvalid
		}
		resolution = "已核实学校及校区：" + m.School + " · " + m.Campus + "（" + m.City + "）。请前往校园认证选择该校区。"
	} else if !shared.ValidLength(resolution, 1, 300) {
		return shared.ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if in.Mapping != nil {
			if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
				return err
			}
		}
		var r domain.SchoolSuggestion
		if err := storage.Lock(tx, &r, id); err != nil {
			return err
		}
		if r.Status != "OPEN" {
			return shared.ErrState
		}
		if in.Mapping != nil {
			if err := s.ensureSuggestionMapping(tx, admin, *in.Mapping); err != nil {
				return err
			}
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

// Caller holds IdentityWriteLock. Never re-enable or remap an existing entry here.
func (s *Service) ensureSuggestionMapping(tx *gorm.DB, admin shared.ID, m SuggestionInput) error {
	ensure := func(query *gorm.DB, resource string, row any, id *shared.ID, enabled *bool) error {
		found := query.Limit(1).Find(row)
		if found.Error != nil {
			return found.Error
		}
		if found.RowsAffected > 0 {
			if !*enabled {
				return shared.Problem(409, "suggestion_entry_disabled")
			}
			return nil
		}
		*id = s.ID()
		if err := writeDictionary(tx, 0, row); err != nil {
			return err
		}
		return s.Governance.Audit(tx, admin, "dictionary_"+resource, *id, "")
	}
	school := domain.School{Name: m.School, Enabled: true}
	if err := ensure(tx.Where("name=?", m.School), "schools", &school, &school.ID, &school.Enabled); err != nil {
		return err
	}
	city := domain.City{Name: m.City, Enabled: true}
	if err := ensure(tx.Where("name=?", m.City), "cities", &city, &city.ID, &city.Enabled); err != nil {
		return err
	}
	campus := domain.Campus{Name: m.Campus, SchoolID: school.ID, CityID: city.ID, Enabled: true}
	match := tx.Where("school_id=? AND name=?", school.ID, m.Campus)
	if err := ensure(match, "campuses", &campus, &campus.ID, &campus.Enabled); err != nil {
		return err
	}
	if campus.CityID != city.ID {
		return shared.Problem(409, "suggestion_city_conflict")
	}
	return nil
}
