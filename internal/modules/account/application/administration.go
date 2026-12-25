package application

import (
	"context"
	"strings"

	"csu-teamup/internal/modules/account/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) Allowed(ctx context.Context, admin shared.ID, permission string) (bool, error) {
	var count int64
	err := s.DB.WithContext(ctx).Table("admin_roles").Joins("JOIN role_permissions ON role_permissions.role_code=admin_roles.role_code").
		Where("admin_roles.admin_id=? AND role_permissions.permission_code=?", admin, permission).Count(&count).Error
	return count != 0, err
}

func (s *Service) BootstrapAdmin(ctx context.Context, username, password string) (domain.Admin, error) {
	if !shared.ValidLength(strings.TrimSpace(username), 3, 50) {
		return domain.Admin{}, shared.ErrInvalid
	}
	hash, err := PasswordHash(password)
	if err != nil {
		return domain.Admin{}, err
	}
	a := domain.Admin{ID: s.ID(), Username: username, PasswordHash: hash, Status: "ACTIVE", AuthVersion: 1, MustChange: true}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(82179530)").Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&domain.Admin{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return shared.ErrState
		}
		if err := tx.Create(&a).Error; err != nil {
			return err
		}
		return tx.Create(&domain.AdminRole{AdminID: a.ID, RoleCode: "SYSTEM"}).Error
	})
	return a, err
}

func (s *Service) CreateAdmin(ctx context.Context, actor shared.ID, username, password string) (domain.Admin, error) {
	if !shared.ValidLength(strings.TrimSpace(username), 3, 50) {
		return domain.Admin{}, shared.ErrInvalid
	}
	hash, err := PasswordHash(password)
	if err != nil {
		return domain.Admin{}, err
	}
	a := domain.Admin{ID: s.ID(), Username: username, PasswordHash: hash, Status: "ACTIVE", AuthVersion: 1, MustChange: true}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&a).Error; err != nil {
			return err
		}
		return s.Governance.Audit(tx, actor, "admin_created", a.ID, "")
	})
	return a, err
}

func (s *Service) SetAdminRole(ctx context.Context, actor, admin shared.ID, role string, grant bool) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(82179530)").Error; err != nil {
			return err
		}
		var a domain.Admin
		if err := storage.Lock(tx, &a, admin); err != nil {
			return err
		}
		var r domain.Role
		if err := tx.Take(&r, "code=?", role).Error; err != nil {
			return storage.Missing(err)
		}
		entry := domain.AdminRole{AdminID: admin, RoleCode: role}
		if grant {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&entry).Error; err != nil {
				return err
			}
		} else {
			if role == "SYSTEM" && actor == admin {
				return shared.Problem(409, "cannot_remove_own_system_role")
			}
			if err := tx.Delete(&entry).Error; err != nil {
				return err
			}
		}
		action := "admin_role_granted"
		if !grant {
			action = "admin_role_revoked"
		}
		return s.Governance.Audit(tx, actor, action, admin, role)
	})
}

func (s *Service) SetAdminStatus(ctx context.Context, actor, id shared.ID, enabled bool) error {
	if actor == id {
		return shared.ErrState
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(82179530)").Error; err != nil {
			return err
		}
		var a domain.Admin
		if err := storage.Lock(tx, &a, id); err != nil {
			return err
		}
		status := "DISABLED"
		if enabled {
			status = "ACTIVE"
		}
		if a.Status == status {
			return nil
		}
		if err := tx.Model(&a).Updates(map[string]any{"status": status, "auth_version": a.AuthVersion + 1}).Error; err != nil {
			return err
		}
		return s.Governance.Audit(tx, actor, "admin_"+strings.ToLower(status), id, "")
	})
}

func (s *Service) AccountAction(ctx context.Context, admin, id shared.ID, action, reason string) error {
	if !shared.OneOf(action, "disable", "restore", "revoke-sessions", "complete-deletion") || (action == "disable" && !shared.ValidLength(strings.TrimSpace(reason), 1, 300)) {
		return shared.ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		var u domain.User
		if err := storage.Lock(tx, &u, id); err != nil {
			return err
		}
		switch action {
		case "revoke-sessions":
			if err := tx.Model(&u).Update("auth_version", u.AuthVersion+1).Error; err != nil {
				return err
			}
		case "disable":
			if u.Status == "DISABLED" {
				return nil
			}
			if u.Status != "ACTIVE" {
				return shared.ErrState
			}
			if err := tx.Model(&u).Updates(map[string]any{"auth_version": u.AuthVersion + 1, "status": "DISABLED", "reason": reason}).Error; err != nil {
				return err
			}
			if err := s.Recruitment.HideOwned(tx, id); err != nil {
				return err
			}
			if err := s.Recruitment.DetachUser(tx, id, true, "account_restricted"); err != nil {
				return err
			}
		case "restore":
			if u.Status == "ACTIVE" {
				return nil
			}
			if u.Status != "DISABLED" {
				return shared.ErrState
			}
			if err := tx.Model(&u).Updates(map[string]any{"status": "ACTIVE", "reason": ""}).Error; err != nil {
				return err
			}
		case "complete-deletion":
			if err := s.completeDeletion(tx, u); err != nil {
				return err
			}
		}
		return s.Governance.Audit(tx, admin, "account_"+action, id, reason)
	})
}

func (s *Service) RequestDeletion(ctx context.Context, p domain.Principal, proof domain.DeletionProof, confirmed bool) error {
	if !confirmed {
		return shared.ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		var u domain.User
		if err := storage.Lock(tx, &u, p.ID); err != nil {
			return err
		}
		if u.Status != "ACTIVE" || u.AuthVersion != p.Version {
			return shared.ErrState
		}
		if err := s.Recruitment.EnsureNoActiveOwnership(tx, u.ID); err != nil {
			return err
		}
		if proof.Email != "" {
			email, err := s.ConsumeEmail(ctx, p.ID, domain.EmailProof{Email: proof.Email, Challenge: proof.Challenge, Code: proof.Code}, "deletion")
			if err != nil {
				return err
			}
			if u.Email == nil || *u.Email != email {
				return shared.ErrState
			}
		} else {
			phone, err := s.ConsumeSMS(ctx, p.ID, domain.Proof{Phone: proof.Phone, Challenge: proof.Challenge, Code: proof.Code}, "deletion")
			if err != nil {
				return err
			}
			if u.Phone == nil || *u.Phone != phone {
				return shared.ErrState
			}
		}
		t := shared.Now()
		if err := tx.Model(&u).Updates(map[string]any{"status": "DELETION_PENDING", "deletion_requested_at": t, "auth_version": u.AuthVersion + 1}).Error; err != nil {
			return err
		}
		return s.Recruitment.DetachUser(tx, u.ID, false, "account_deletion")
	})
}

func (s *Service) completeDeletion(tx *gorm.DB, u domain.User) error {
	if u.Status == "DELETED" {
		return nil
	}
	if u.Status != "DELETION_PENDING" {
		return shared.ErrState
	}
	for _, erase := range []func(*gorm.DB, shared.ID) error{
		s.Campus.EraseUserData,
		s.Recruitment.EraseUserData,
		s.Notification.EraseUserData,
		s.Governance.EraseUserData,
		s.Asset.EraseUserData,
	} {
		if err := erase(tx, u.ID); err != nil {
			return err
		}
	}
	if s.Chat != nil {
		if err := s.Chat.EraseUserData(tx, u.ID); err != nil {
			return err
		}
	}
	return tx.Model(&u).Updates(map[string]any{"status": "DELETED", "email": nil, "phone": nil, "pending_username": "", "username_request_id": 0, "username_rejected": false, "nickname_next_at": nil, "username": nil, "password_hash": nil, "nickname": "已注销用户", "avatar_id": 0, "bio": "", "interests": nil, "skills": nil, "agreement": "", "reason": ""}).Error
}

type AdminUserView struct {
	domain.User
	Verified bool `json:"verified"`
}

func (s *Service) AdminUsers(ctx context.Context, status string, limit, offset int) ([]AdminUserView, error) {
	q := s.DB.WithContext(ctx).Model(&domain.User{}).Select(`users.id, CASE WHEN email IS NOT NULL THEN LEFT(email,2)||'***'||SUBSTRING(email FROM POSITION('@' IN email)) END email,
	  CASE WHEN phone IS NOT NULL THEN LEFT(phone,6)||'****'||RIGHT(phone,4) END phone,
	  users.username,users.pending_username,users.username_request_id,users.nickname,users.status,users.created_at,users.deletion_requested_at,
	  EXISTS(SELECT 1 FROM identities i WHERE i.user_id=users.id AND i.revoked_at IS NULL AND i.valid_until > NOW()) verified`)
	if status == "CURRENT" {
		q = q.Where("NOT users.is_test AND users.status <> 'DELETED' AND users.created_at <= ?", shared.Now())
	} else if status != "" {
		q = q.Where("users.status=?", status)
	}
	out := make([]AdminUserView, 0)
	err := q.Order("(users.username_request_id > 0) DESC NULLS LAST, id DESC").Limit(limit).Offset(offset).Scan(&out).Error
	return out, err
}

func (s *Service) AdminAccounts(ctx context.Context, limit, offset int) ([]domain.Admin, error) {
	out := make([]domain.Admin, 0)
	err := s.DB.WithContext(ctx).Order("id DESC").Limit(limit).Offset(offset).Find(&out).Error
	return out, err
}

func (s *Service) AdminRoles(ctx context.Context, admin shared.ID) (map[string]any, error) {
	var assigned []domain.AdminRole
	db := s.DB.WithContext(ctx)
	if err := db.Where("admin_id=?", admin).Order("role_code").Find(&assigned).Error; err != nil {
		return nil, err
	}
	var definitions []domain.RolePermission
	if err := db.Order("role_code,permission_code").Find(&definitions).Error; err != nil {
		return nil, err
	}
	roles := make(map[string][]string)
	for _, item := range definitions {
		roles[item.RoleCode] = append(roles[item.RoleCode], item.PermissionCode)
	}
	return map[string]any{"assigned": assigned, "definitions": roles}, nil
}
