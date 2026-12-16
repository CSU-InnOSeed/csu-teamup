package application

import (
	"context"
	"strings"

	assetdomain "csu-teamup/internal/modules/asset/domain"
	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type ContactInput struct {
	Type    string    `json:"type"`
	Value   string    `json:"value,omitempty"`
	AssetID shared.ID `json:"asset_id,string,omitempty"`
	Note    string    `json:"note,omitempty"`
}

// Only an explicit choice permits empty contacts. Legacy clients that send
// real contacts continue to use external mode.
func contactChoice(mode string, inputs []ContactInput) (string, error) {
	if mode == "" {
		mode = "EXTERNAL"
	}
	if (mode == "EXTERNAL" && len(inputs) >= 1 && len(inputs) <= 3) || (mode == "IN_APP" && len(inputs) == 0) {
		return mode, nil
	}
	return "", shared.Problem(422, "contact_choice_required")
}

func (s *Service) prepareContacts(id shared.ID, inputs []ContactInput) ([]domain.Contact, []shared.ID, error) {
	if len(inputs) > 3 {
		return nil, nil, shared.ErrInvalid
	}
	ids := make([]shared.ID, 0, len(inputs))
	contacts := make([]domain.Contact, 0, len(inputs))
	for _, in := range inputs {
		value := strings.TrimSpace(in.Value)
		if !shared.ValidLength(in.Note, 0, 100) {
			return nil, nil, shared.ErrInvalid
		}
		c := domain.Contact{ID: s.ID(), RecruitmentID: id, Type: in.Type, AssetID: in.AssetID, Note: in.Note}
		switch in.Type {
		case "WECHAT", "QQ", "QQ_GROUP":
			if !shared.ValidLength(value, 1, 100) || in.AssetID != 0 {
				return nil, nil, shared.ErrInvalid
			}
			var err error
			c.Encrypted, err = s.Cipher.Seal([]byte(value))
			if err != nil {
				return nil, nil, err
			}
		case "WECHAT_QR", "QQ_QR":
			if value != "" || in.AssetID <= 0 {
				return nil, nil, shared.ErrInvalid
			}
			ids = append(ids, in.AssetID)
		default:
			return nil, nil, shared.ErrInvalid
		}
		contacts = append(contacts, c)
	}
	return contacts, ids, nil
}
func (s *Service) replaceContacts(tx *gorm.DB, user, id shared.ID, inputs []ContactInput) error {
	contacts, ids, err := s.prepareContacts(id, inputs)
	if err != nil {
		return err
	}
	if err := s.Bindings.ReplaceAssets(tx, user, id, assetdomain.AssetContact, ids); err != nil {
		return err
	}
	if err := tx.Delete(&domain.Contact{}, "recruitment_id=?", id).Error; err != nil {
		return err
	}
	if len(contacts) == 0 {
		return nil
	}
	return tx.Create(&contacts).Error
}

func (s *Service) Contacts(ctx context.Context, user, id shared.ID) ([]domain.ContactView, error) {
	db := s.DB.WithContext(ctx)
	if _, err := s.ContactAccess(db, user, id); err != nil {
		return nil, err
	}
	return s.ContactValues(db, id)
}

func (s *Service) ContactValues(tx *gorm.DB, id shared.ID) ([]domain.ContactView, error) {
	var rows []domain.Contact
	if err := tx.Where("recruitment_id=?", id).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]domain.ContactView, 0, len(rows))
	for _, c := range rows {
		view := domain.ContactView{Contact: c}
		if len(c.Encrypted) > 0 {
			value, err := s.Cipher.Open(c.Encrypted)
			if err != nil {
				return nil, err
			}
			view.Value = string(value)
		}
		result = append(result, view)
	}
	return result, nil
}

func (c Commands) UpdateContacts(user, id shared.ID, version int, mode string, inputs []ContactInput) error {
	s, tx := c.service, c.tx
	var r domain.Recruitment
	if err := storage.Lock(tx, &r, id); err != nil {
		return err
	}
	if user != r.OwnerID {
		return shared.ErrMissing
	}
	if _, err := s.Campus.RequireCampus(tx, user); err != nil {
		return err
	}
	if r.ActivityStatus != "ACTIVE" || r.ModerationStatus != "NORMAL" {
		return shared.ErrState
	}
	if version != r.Version {
		return shared.ErrVersion
	}
	mode, err := contactChoice(mode, inputs)
	if err != nil {
		return err
	}
	if err := s.replaceContacts(tx, user, id, inputs); err != nil {
		return err
	}
	if err := tx.Model(&r).Updates(map[string]any{"version": r.Version + 1, "contact_mode": mode}).Error; err != nil {
		return err
	}
	return s.notifyMembers(tx, r, "CONTACTS_CHANGED", id)
}
