package infrastructure

import (
	"time"

	"csu-teamup/internal/modules/asset/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Bindings struct{}

// BindAssets attaches owned uploads to a business record while holding their rows.
func (Bindings) BindAssets(tx *gorm.DB, user, parent shared.ID, purpose string, ids []shared.ID) error {
	if len(ids) == 0 {
		return nil
	}
	var assets []domain.Asset
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ? AND owner_id = ? AND purpose = ? AND ready", ids, user, purpose).Order("id").Find(&assets).Error; err != nil {
		return err
	}
	if len(assets) != len(ids) {
		return shared.Problem(422, "invalid_asset")
	}
	for _, a := range assets {
		if !a.CanBindTo(parent, shared.Now()) {
			return shared.Problem(422, "invalid_asset")
		}
	}
	return tx.Model(&domain.Asset{}).Where("id IN ?", ids).Updates(map[string]any{"parent_id": parent, "delete_after": nil}).Error
}

func (b Bindings) ReplaceAssets(tx *gorm.DB, user, parent shared.ID, purpose string, ids []shared.ID) error {
	if err := b.BindAssets(tx, user, parent, purpose, ids); err != nil {
		return err
	}
	q := tx.Model(&domain.Asset{}).Where("parent_id = ? AND purpose = ?", parent, purpose)
	if len(ids) > 0 {
		q = q.Where("id NOT IN ?", ids)
	}
	return q.Updates(map[string]any{"parent_id": 0, "delete_after": shared.Now()}).Error
}

func (Bindings) AssetIDs(tx *gorm.DB, purpose string, parent shared.ID) ([]string, error) {
	var ids []shared.ID
	err := tx.Model(&domain.Asset{}).Where("purpose=? AND parent_id=? AND ready AND (delete_after IS NULL OR delete_after>?)", purpose, parent, shared.Now()).Order("id").Pluck("id", &ids).Error
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, shared.Number(id))
	}
	return out, err
}

func (Bindings) ExtendAssets(tx *gorm.DB, purpose string, parent shared.ID, until time.Time) error {
	return tx.Model(&domain.Asset{}).Where("purpose = ? AND parent_id = ?", purpose, parent).Update("delete_after", until).Error
}
