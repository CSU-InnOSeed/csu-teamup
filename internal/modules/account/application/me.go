package application

import (
	"context"
	"errors"
	"strings"

	"csu-teamup/internal/modules/account/domain"
	assetdomain "csu-teamup/internal/modules/asset/domain"
	campusdomain "csu-teamup/internal/modules/campus/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) Profile(tx *gorm.DB, user shared.ID) (domain.Profile, error) {
	var u domain.User
	if err := tx.Take(&u, "id=?", user).Error; err != nil {
		return domain.Profile{}, storage.Missing(err)
	}
	switch u.Status {
	case "DELETED", "DELETION_PENDING":
		return domain.Profile{ID: user, Nickname: "已注销用户"}, nil
	case "DISABLED":
		return domain.Profile{ID: user, Nickname: "账号已停用"}, nil
	}
	p := domain.Profile{ID: user, Nickname: u.Nickname, AvatarID: u.AvatarID, Bio: u.Bio, Interests: u.Interests, Skills: u.Skills}
	i, err := s.Campus.Identity(tx, user)
	if err != nil {
		return p, err
	}
	if i.Valid(shared.Now()) {
		var school campusdomain.School
		if err := tx.Take(&school, "id=?", i.SchoolID).Error; err != nil {
			return p, err
		}
		p.Verified = true
		p.SchoolID = i.SchoolID
		p.CampusID = i.CampusID
		p.School = school.Name
	}
	return p, nil
}

func (s *Service) EditProfile(ctx context.Context, user shared.ID, in domain.ProfileChange) (domain.User, error) {
	var u domain.User
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := storage.Lock(tx, &u, user); err != nil {
			return err
		}
		if err := u.UpdateProfile(in); err != nil {
			return err
		}
		if in.AvatarID != nil {
			var ids []shared.ID
			if *in.AvatarID != 0 {
				ids = append(ids, *in.AvatarID)
			}
			if err := s.Bindings.ReplaceAssets(tx, user, user, assetdomain.AssetAvatar, ids); err != nil {
				return err
			}
			u.AvatarID = *in.AvatarID
		}
		return tx.Save(&u).Error
	})
	return u, err
}

func (s *Service) MyAccount(ctx context.Context, user shared.ID) (map[string]any, error) {
	db := s.DB.WithContext(ctx)
	var u domain.User
	if err := db.Take(&u, "id=?", user).Error; err != nil {
		return nil, storage.Missing(err)
	}
	verification, err := s.Campus.MyVerification(ctx, user)
	if err != nil {
		return nil, err
	}
	counts, err := s.Recruitment.AccountCounts(db, user)
	if err != nil {
		return nil, err
	}
	return map[string]any{"account": u, "verification": verification, "owned_count": counts.Owned, "joined_count": counts.Joined, "pending_total": counts.PendingTotal, "pending_applications": counts.PendingApplications, "pending_transfers": counts.PendingTransfers, "pending_invitations": counts.PendingInvitations, "pending_waitlist": counts.PendingWaitlist}, nil
}

func (s *Service) RequestUsername(ctx context.Context, id shared.ID, raw string) error {
	name, err := domain.NormalizeUsername(raw)
	if err != nil {
		return err
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u domain.User
		if err := storage.Lock(tx, &u, id); err != nil {
			return err
		}
		if u.Status != "ACTIVE" || u.Username == nil {
			return shared.ErrForbidden
		}
		if u.UsernameRequestID != 0 || strings.EqualFold(*u.Username, name) {
			return shared.Problem(409, "username_request_conflict")
		}
		if taken, err := usernameExists(tx, name, id); err != nil {
			return err
		} else if taken {
			return shared.Problem(409, "username_unavailable")
		}
		return tx.Model(&u).Updates(map[string]any{"pending_username": name, "username_request_id": s.ID(), "username_rejected": false}).Error
	})
}

func (s *Service) ReviewUsername(ctx context.Context, admin, id, request shared.ID, decision string) error {
	if request == 0 || (decision != "approve" && decision != "reject") {
		return shared.ErrInvalid
	}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u domain.User
		if err := storage.Lock(tx, &u, id); err != nil {
			return err
		}
		if u.Status != "ACTIVE" || u.UsernameRequestID != request || u.PendingUsername == "" {
			return shared.Problem(409, "username_request_conflict")
		}
		values := map[string]any{"pending_username": "", "username_request_id": 0, "username_rejected": decision == "reject"}
		if decision == "approve" {
			if taken, err := usernameExists(tx, u.PendingUsername, id); err != nil {
				return err
			} else if taken {
				return shared.Problem(409, "username_unavailable")
			}
			values["username"] = u.PendingUsername
		}
		if err := tx.Model(&u).Updates(values).Error; err != nil {
			return err
		}
		return s.Governance.Audit(tx, admin, "username_"+decision, id, u.PendingUsername)
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return shared.Problem(409, "username_unavailable")
	}
	return err
}
