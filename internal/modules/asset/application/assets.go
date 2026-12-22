package application

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"time"

	"csu-teamup/internal/modules/asset/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const maxImage = 10 << 20

func assetKey(id shared.ID) string { return "teamup/assets/" + shared.Number(id) }

func (s *Service) Upload(ctx context.Context, user shared.ID, purpose string, body io.Reader) (domain.Asset, error) {
	limit := int64(maxImage)
	switch purpose {
	case domain.AssetAvatar:
		limit = 5 << 20
	case domain.AssetVerification, domain.AssetRecruitment, domain.AssetContact, domain.AssetReport, domain.AssetFeedback:
	default:
		return domain.Asset{}, shared.ErrInvalid
	}
	clean, mime, err := prepareImage(ctx, body, limit, purpose)
	if err != nil {
		return domain.Asset{}, err
	}
	expiry := shared.Now().Add(24 * time.Hour)
	a := domain.Asset{ID: s.ID(), OwnerID: user, Purpose: purpose, MIME: mime, Size: int64(len(clean)), DeleteAfter: &expiry}
	if err := s.DB.WithContext(ctx).Create(&a).Error; err != nil {
		return domain.Asset{}, err
	}
	if err := s.Objects.Put(ctx, assetKey(a.ID), mime, clean); err != nil {
		return domain.Asset{}, shared.ErrUnavailable
	}
	a.Ready = true
	if err := s.DB.WithContext(ctx).Model(&a).Update("ready", true).Error; err != nil {
		return domain.Asset{}, err
	}
	return a, nil
}

func prepareImage(ctx context.Context, body io.Reader, limit int64, purpose string) ([]byte, string, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, "", shared.ErrInvalid
	}
	if int64(len(data)) > limit {
		return nil, "", shared.Problem(422, "image_too_large")
	}
	size, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || size.Width < 1 || size.Height < 1 {
		return nil, "", shared.Problem(422, "invalid_image")
	}
	if int64(size.Width)*int64(size.Height) > 24_000_000 {
		return nil, "", shared.Problem(422, "image_too_many_pixels")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", shared.Problem(422, "invalid_image")
	}
	return encodeImage(ctx, src, format, limit, purpose)
}

func (s *Service) ReadableAsset(ctx context.Context, user, id, contextID shared.ID) (domain.Asset, error) {
	db := s.DB.WithContext(ctx)
	var a domain.Asset
	if err := db.Take(&a, "id = ? AND ready AND (delete_after IS NULL OR delete_after > ?)", id, shared.Now()).Error; err != nil {
		return domain.Asset{}, storage.Missing(err)
	}
	if a.ParentID == 0 {
		if user == 0 || a.OwnerID != user {
			return domain.Asset{}, shared.ErrMissing
		}
	} else {
		switch a.Purpose {
		case domain.AssetVerification, domain.AssetReport, domain.AssetFeedback:
			if user == 0 || a.OwnerID != user {
				return domain.Asset{}, shared.ErrMissing
			}
		case domain.AssetRecruitment:
			r, _, err := s.Recruitment.Readable(db, user, a.ParentID)
			if err != nil {
				return domain.Asset{}, err
			}
			if r.ActivityStatus != "ACTIVE" {
				return domain.Asset{}, shared.ErrMissing
			}
		case domain.AssetContact:
			if _, err := s.Recruitment.ContactAccess(db, user, a.ParentID); err != nil {
				return domain.Asset{}, err
			}
		case domain.AssetAvatar:
			if user != a.OwnerID {
				if _, err := s.Recruitment.PublicProfile(ctx, user, a.OwnerID, contextID); err != nil {
					return domain.Asset{}, err
				}
			}
		default:
			return domain.Asset{}, shared.ErrMissing
		}
	}
	return a, nil
}

func (s *Service) FetchAsset(ctx context.Context, a domain.Asset) (domain.File, error) {
	body, err := s.Objects.Get(ctx, assetKey(a.ID))
	if err != nil {
		return domain.File{}, shared.ErrUnavailable
	}
	return domain.File{Body: body, MIME: a.MIME}, nil
}

func (s *Service) ReviewAsset(ctx context.Context, admin, id, parent shared.ID, purpose string) (domain.File, error) {
	db := s.DB.WithContext(ctx)
	var a domain.Asset
	if err := db.Take(&a, "id=? AND parent_id=? AND purpose=? AND ready AND (delete_after IS NULL OR delete_after>?)", id, parent, purpose, shared.Now()).Error; err != nil {
		return domain.File{}, storage.Missing(err)
	}
	if err := s.Governance.Audit(db, admin, "read_"+purpose, id, ""); err != nil {
		return domain.File{}, err
	}
	file, err := s.FetchAsset(ctx, a)
	if err != nil || purpose != domain.AssetVerification {
		return file, err
	}
	defer file.Body.Close()
	src, _, err := image.Decode(file.Body)
	if err != nil {
		return domain.File{}, shared.ErrUnavailable
	}
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Copy(dst, dst.Bounds().Min, src, src.Bounds(), draw.Over, nil)
	label := fmt.Sprintf("Reviewer %d | %s", admin, shared.Now().In(shared.Shanghai()).Format(time.DateTime))
	face := basicfont.Face7x13
	w := font.MeasureString(face, label).Ceil() + 12
	for y := dst.Bounds().Min.Y + 22; y < dst.Bounds().Max.Y+22; y += max(100, dst.Bounds().Dy()/4) {
		rect := image.Rect(dst.Bounds().Min.X, y-17, dst.Bounds().Min.X+w, y+3)
		draw.Draw(dst, rect, image.NewUniform(color.RGBA{A: 180}), image.Point{}, draw.Over)
		d := font.Drawer{Dst: dst, Src: image.White, Face: face, Dot: fixed.P(rect.Min.X+6, y-2)}
		d.DrawString(label)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 94}); err != nil {
		return domain.File{}, err
	}
	return domain.File{Body: io.NopCloser(&buf), MIME: "image/jpeg"}, nil
}

func (s *Service) CleanAsset(ctx context.Context) (bool, error) {
	var found bool
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var a domain.Asset
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("delete_after <= ? AND (next_delete_attempt IS NULL OR next_delete_attempt <= ?)", shared.Now(), shared.Now()).Order("delete_after").Take(&a).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		if err := s.Objects.Delete(ctx, assetKey(a.ID)); err != nil {
			return tx.Model(&a).Updates(map[string]any{"delete_failures": a.DeleteFailures + 1, "next_delete_attempt": shared.Now().Add(time.Duration(min(1<<min(a.DeleteFailures, 10), 1440)) * time.Minute)}).Error
		}
		return tx.Delete(&a).Error
	})
	return found, err
}
