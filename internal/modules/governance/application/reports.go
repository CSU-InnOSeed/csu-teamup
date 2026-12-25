package application

import (
	"context"
	"errors"
	"strings"
	"time"

	assetdomain "csu-teamup/internal/modules/asset/domain"
	"csu-teamup/internal/modules/governance/domain"
	recruitmentdomain "csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ReportInput struct {
	Messages    []string  `json:"message_ids"`
	Type        string    `json:"object_type"`
	Object      shared.ID `json:"object_id,string"`
	Context     shared.ID `json:"context_id,string"`
	Reason      string    `json:"reason"`
	Description string    `json:"description"`
	Assets      []string  `json:"asset_ids"`
}

func (s *Service) Report(ctx context.Context, user shared.ID, in ReportInput) (domain.Report, error) {
	in.Description = strings.TrimSpace(in.Description)
	if !shared.ValidLength(in.Description, 10, 500) || len(in.Assets) > 3 || !shared.OneOf(in.Reason, "FRAUD", "HARASSMENT", "FEES", "PRIVACY", "OTHER") {
		return domain.Report{}, shared.ErrInvalid
	}
	ids, err := shared.ParseIDs(in.Assets)
	if err != nil {
		return domain.Report{}, err
	}
	db := s.DB.WithContext(ctx)
	switch in.Type {
	case "CHAT":
		// Read actual message rows inside the write transaction.
	case "RECRUITMENT":
		if _, _, err := s.Recruitment.Readable(db, user, in.Object); err != nil {
			return domain.Report{}, err
		}
		in.Context = in.Object
	case "USER":
		if _, err := s.Recruitment.PublicProfile(ctx, user, in.Object, in.Context); err != nil {
			return domain.Report{}, err
		}
	case "CONTACT":
		if _, err := s.Recruitment.ContactAccess(db, user, in.Context); err != nil {
			return domain.Report{}, err
		}
		var c recruitmentdomain.Contact
		if err := db.Take(&c, "id=? AND recruitment_id=?", in.Object, in.Context).Error; err != nil {
			return domain.Report{}, storage.Missing(err)
		}
	default:
		return domain.Report{}, shared.ErrInvalid
	}
	var r domain.Report
	chatAttempt, merged := false, false
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.TeamWriteLock).Error; err != nil {
			return err
		}
		status, err := s.Account.LockUserStatus(tx, user)
		if err != nil {
			return err
		}
		if status != "ACTIVE" {
			return shared.ErrForbidden
		}
		var rows []domain.ChatEvidence
		var key string
		if in.Type == "CHAT" {
			key = s.receipt(user, in)
			var prev domain.ChatReceipt
			if err = tx.Where("digest=?", key).Limit(1).Find(&prev).Error; err != nil {
				return err
			}
			if prev.ReportID != 0 {
				return tx.Take(&r, "id=? AND user_id=?", prev.ReportID, user).Error
			}
			rows, err = s.excerpts(tx, user, &in)
			if err != nil {
				return err
			}
			chatAttempt = true
		}
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&r, "user_id=? AND object_type=? AND object_id=? AND status IN ('OPEN','IN_REVIEW')", user, in.Type, in.Object).Error
		if err == nil {
			assets, err := s.Bindings.AssetIDs(tx, assetdomain.AssetReport, r.ID)
			if err != nil {
				return err
			}
			if len(assets)+len(ids) > 3 {
				return shared.ErrInvalid
			}
			combined := r.Description + "\n" + in.Description
			if !shared.ValidLength(combined, 10, 500) {
				return shared.ErrInvalid
			}
			if err := s.Bindings.BindAssets(tx, user, r.ID, assetdomain.AssetReport, ids); err != nil {
				return err
			}
			r.Description = combined
			merged = true
			if err := storeEvidence(tx, r.ID, rows, key); err != nil {
				return err
			}
			return tx.Model(&r).Update("description", combined).Error
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		t := shared.Now().In(shared.Shanghai())
		y, m, d := t.Date()
		start := time.Date(y, m, d, 0, 0, 0, 0, shared.Shanghai())
		var count int64
		if err := tx.Model(&domain.Report{}).Where("user_id=? AND created_at>=?", user, start).Count(&count).Error; err != nil {
			return err
		}
		if count >= 10 {
			return &shared.Error{Status: 429, Code: "report_rate_limited", Retry: int64(start.AddDate(0, 0, 1).Sub(t)/time.Second) + 1}
		}
		r = domain.Report{ID: s.ID(), UserID: user, ObjectType: in.Type, ObjectID: in.Object, ContextID: in.Context, Reason: in.Reason, Description: in.Description, Status: "OPEN"}
		if err := tx.Create(&r).Error; err != nil {
			return err
		}
		if err := storeEvidence(tx, r.ID, rows, key); err != nil {
			return err
		}
		return s.Bindings.BindAssets(tx, user, r.ID, assetdomain.AssetReport, ids)
	})
	if chatAttempt {
		// Do not retain an excerpt, a report reference or the reporter's identity here.
		result := "CREATED"
		if err != nil {
			result = "FAILED"
		}
		if err == nil && merged {
			result = "MERGED"
		}
		_ = storage.Observe(db, 0, "chat_report", 0, result)
	}
	return r, err
}

func (s *Service) Reports(ctx context.Context, user shared.ID, filter string, limit, offset int) ([]domain.Report, error) {
	q := s.DB.WithContext(ctx).Model(&domain.Report{})
	if user != 0 {
		q = q.Where("user_id=?", user)
	}
	if user == 0 && filter == "UNRESOLVED" {
		q = q.Where("status IN ('OPEN','IN_REVIEW')")
	} else if filter != "" {
		q = q.Where("status=?", filter)
	}
	rows := make([]domain.Report, 0)
	err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

func (s *Service) ResolveReport(ctx context.Context, admin, id shared.ID, status, resolution string) error {
	if !shared.OneOf(status, "IN_REVIEW", "RESOLVED", "DISMISSED") || !shared.ValidLength(strings.TrimSpace(resolution), 0, 500) || (status != "IN_REVIEW" && strings.TrimSpace(resolution) == "") {
		return shared.ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var r domain.Report
		if err := storage.Lock(tx, &r, id); err != nil {
			return err
		}
		if r.Status == status {
			return nil
		}
		if !shared.OneOf(r.Status, "OPEN", "IN_REVIEW") {
			return shared.ErrState
		}
		updates := map[string]any{"status": status}
		if status != "IN_REVIEW" {
			updates["resolution"] = resolution
			updates["decided_at"] = shared.Now()
			days := 90
			if r.ObjectType == "CHAT" {
				days = 30
			}
			if err := s.Bindings.ExtendAssets(tx, assetdomain.AssetReport, r.ID, shared.Now().AddDate(0, 0, days)); err != nil {
				return err
			}
			if err := s.Notification.Notify(tx, r.UserID, "REPORT_RESOLVED", r.ID, 0); err != nil {
				return err
			}
		}
		if err := tx.Model(&r).Updates(updates).Error; err != nil {
			return err
		}
		return s.Audit(tx, admin, "report_"+status, id, "")
	})
}

func (s *Service) MyReport(ctx context.Context, user, id shared.ID) (map[string]any, error) {
	db := s.DB.WithContext(ctx)
	var r domain.Report
	if err := db.Take(&r, "id=? AND user_id=?", id, user).Error; err != nil {
		return nil, storage.Missing(err)
	}
	assets, err := s.Bindings.AssetIDs(db, assetdomain.AssetReport, id)
	return map[string]any{"report": r, "asset_ids": assets}, err
}
