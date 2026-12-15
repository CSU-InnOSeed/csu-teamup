package application

import (
	"context"
	"encoding/json"
	"time"

	chat "csu-teamup/internal/modules/chat/domain"
	chatstore "csu-teamup/internal/modules/chat/infrastructure"
	"csu-teamup/internal/modules/governance/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) excerpts(tx *gorm.DB, user shared.ID, in *ReportInput) ([]domain.ChatEvidence, error) {
	ids, err := shared.ParseIDs(in.Messages)
	if err != nil || len(ids) < 1 || len(ids) > 10 {
		return nil, shared.ErrInvalid
	}
	c, err := chatstore.ConversationFor(tx, user, in.Object)
	if err != nil {
		return nil, err
	}
	in.Context = c.RecruitmentID
	var messages []chat.ChatMessage
	if err = tx.Where("conversation_id=? AND sender_id=? AND id IN ?", in.Object, c.Peer(user), ids).Find(&messages).Error; err != nil {
		return nil, err
	}
	if len(messages) != len(ids) {
		return nil, shared.ErrInvalid
	}
	out := make([]domain.ChatEvidence, len(messages))
	for i, m := range messages {
		body, err := s.Cipher.Seal([]byte(m.Body))
		if err != nil {
			return nil, err
		}
		out[i] = domain.ChatEvidence{MessageID: m.ID, SentAt: m.CreatedAt, Body: body}
	}
	return out, nil
}

func (s *Service) receipt(user shared.ID, in ReportInput) string {
	raw, _ := json.Marshal([]any{user, in.Object, in.Messages, in.Description, in.Assets, in.Reason})
	return s.Cipher.Digest(string(raw))
}

func storeEvidence(tx *gorm.DB, id shared.ID, rows []domain.ChatEvidence, key string) error {
	if key == "" {
		return nil
	}
	for i := range rows {
		rows[i].ReportID = id
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
		return err
	}
	return tx.Create(&domain.ChatReceipt{Digest: key, ReportID: id}).Error
}

type Excerpt struct {
	SentAt time.Time `json:"sent_at"`
	Role   string    `json:"sender_role"`
	Body   string    `json:"body"`
}

func (s *Service) Evidence(ctx context.Context, admin, id shared.ID) ([]Excerpt, error) {
	items := []Excerpt{}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var r domain.Report
		if err := tx.Take(&r, "id=? AND object_type='CHAT'", id).Error; err != nil {
			return storage.Missing(err)
		}
		if err := s.Audit(tx, admin, "report_evidence", id, ""); err != nil {
			return err
		}
		if r.DecidedAt != nil && !shared.Now().Before(r.DecidedAt.AddDate(0, 0, 30)) {
			return nil
		}
		var records []domain.ChatEvidence
		if err := tx.Where("report_id=?", id).Order("sent_at,message_id").Find(&records).Error; err != nil {
			return err
		}
		for _, row := range records {
			data, err := s.Cipher.Open(row.Body)
			if err != nil {
				return err
			}
			items = append(items, Excerpt{SentAt: row.SentAt, Role: "被举报方", Body: string(data)})
		}
		return nil
	})
	return items, err
}
