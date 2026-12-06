package application

import (
	"context"

	assetdomain "csu-teamup/internal/modules/asset/domain"
	"csu-teamup/internal/modules/governance/domain"
	recruitmentdomain "csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
)

func (s *Service) AuditLog(ctx context.Context, actor, object shared.ID, action string, limit, offset int) ([]domain.Audit, error) {
	q := s.DB.WithContext(ctx).Model(&domain.Audit{})
	if actor != 0 {
		q = q.Where("admin_id=?", actor)
	}
	if object != 0 {
		q = q.Where("object_id=?", object)
	}
	if action != "" {
		q = q.Where("action=?", action)
	}
	out := make([]domain.Audit, 0)
	err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&out).Error
	return out, err
}

func (s *Service) ReviewContacts(ctx context.Context, admin, reportID shared.ID) ([]recruitmentdomain.ContactView, error) {
	db := s.DB.WithContext(ctx)
	var r domain.Report
	if err := db.Take(&r, "id=? AND object_type='CONTACT' AND status IN ('OPEN','IN_REVIEW')", reportID).Error; err != nil {
		return nil, storage.Missing(err)
	}
	var exists int64
	if err := db.Model(&recruitmentdomain.Contact{}).Where("id=? AND recruitment_id=?", r.ObjectID, r.ContextID).Count(&exists).Error; err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, shared.ErrMissing
	}
	var target recruitmentdomain.Recruitment
	if err := db.Take(&target, "id=? AND activity_status='ACTIVE'", r.ContextID).Error; err != nil {
		return nil, storage.Missing(err)
	}
	if err := s.Account.RequireActive(db, target.OwnerID); err != nil {
		return nil, err
	}
	if err := s.Audit(db, admin, "read_report_contact", reportID, ""); err != nil {
		return nil, err
	}
	rows, err := s.Recruitment.ContactValues(db, r.ContextID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.ID == r.ObjectID {
			return []recruitmentdomain.ContactView{row}, nil
		}
	}
	return nil, shared.ErrMissing
}

func (s *Service) ReportDetail(ctx context.Context, id shared.ID) (map[string]any, error) {
	db := s.DB.WithContext(ctx)
	var r domain.Report
	if err := db.Take(&r, "id=?", id).Error; err != nil {
		return nil, storage.Missing(err)
	}
	assets, err := s.Bindings.AssetIDs(db, assetdomain.AssetReport, id)
	return map[string]any{"report": r, "asset_ids": assets}, err
}

func (s *Service) ReviewContactAsset(ctx context.Context, admin, report, asset shared.ID) (assetdomain.File, error) {
	contacts, err := s.ReviewContacts(ctx, admin, report)
	if err != nil {
		return assetdomain.File{}, err
	}
	if contacts[0].AssetID != asset {
		return assetdomain.File{}, shared.ErrMissing
	}
	var a assetdomain.Asset
	if err := s.DB.WithContext(ctx).Take(&a, "id=? AND purpose=? AND parent_id=? AND delete_after IS NULL", asset, assetdomain.AssetContact, contacts[0].RecruitmentID).Error; err != nil {
		return assetdomain.File{}, storage.Missing(err)
	}
	return s.Asset.FetchAsset(ctx, a)
}
