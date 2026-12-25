package bootstrap

import (
	"context"
	"fmt"

	accountstore "csu-teamup/internal/modules/account/infrastructure"
	assetstore "csu-teamup/internal/modules/asset/infrastructure"
	campusstore "csu-teamup/internal/modules/campus/infrastructure"
	chatstore "csu-teamup/internal/modules/chat/infrastructure"
	governancestore "csu-teamup/internal/modules/governance/infrastructure"
	notificationstore "csu-teamup/internal/modules/notification/infrastructure"
	recruitmentstore "csu-teamup/internal/modules/recruitment/infrastructure"
	"gorm.io/gorm"
)

func Migrate(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(82179528)").Error; err != nil {
			return err
		}
		if err := tx.Exec("CREATE TABLE IF NOT EXISTS schema_versions (version integer PRIMARY KEY)").Error; err != nil {
			return err
		}
		var version int
		if err := tx.Raw("SELECT COALESCE(MAX(version), 0) FROM schema_versions").Scan(&version).Error; err != nil {
			return err
		}
		if version >= 25 {
			return nil
		}
		if version < 1 {
			for _, migrate := range []func(*gorm.DB) error{
				accountstore.Migrate,
				campusstore.Migrate,
				recruitmentstore.Migrate,
				assetstore.Migrate,
				notificationstore.Migrate,
				governancestore.Migrate,
				campusstore.AddConstraints,
				recruitmentstore.AddConstraints,
				notificationstore.AddConstraints,
				governancestore.AddConstraints,
			} {
				if err := migrate(tx); err != nil {
					return err
				}
			}
			for _, f := range [][3]string{
				{"campuses", "school_id", "schools"}, {"campuses", "city_id", "cities"},
				{"school_suggestions", "user_id", "users"}, {"identities", "user_id", "users"},
				{"identities", "school_id", "schools"}, {"identities", "campus_id", "campuses"}, {"identities", "city_id", "cities"},
				{"identities", "verification_id", "verifications"}, {"verifications", "user_id", "users"}, {"verifications", "reviewer_id", "admins"},
				{"verifications", "school_id", "schools"}, {"verifications", "campus_id", "campuses"},
				{"assets", "owner_id", "users"}, {"drafts", "user_id", "users"}, {"recruitments", "owner_id", "users"},
				{"recruitments", "publisher_id", "users"}, {"appeals", "user_id", "users"}, {"recruitments", "school_id", "schools"}, {"recruitments", "campus_id", "campuses"}, {"recruitments", "city_id", "cities"},
				{"recruitments", "verification_id", "verifications"},
				{"applications", "recruitment_id", "recruitments"}, {"applications", "user_id", "users"},
				{"memberships", "recruitment_id", "recruitments"}, {"memberships", "user_id", "users"},
				{"transfers", "recruitment_id", "recruitments"}, {"transfers", "from_user", "users"}, {"transfers", "to_user", "users"},
				{"contacts", "recruitment_id", "recruitments"}, {"reports", "user_id", "users"}, {"notifications", "user_id", "users"},
				{"admin_roles", "admin_id", "admins"},
			} {
				sql := fmt.Sprintf("ALTER TABLE %s ADD FOREIGN KEY (%s) REFERENCES %s(id)", f[0], f[1], f[2])
				if err := tx.Exec(sql).Error; err != nil {
					return err
				}
			}
			for _, sql := range []string{
				"ALTER TABLE recruitments ADD FOREIGN KEY (category) REFERENCES categories(code)",
				"ALTER TABLE admin_roles ADD FOREIGN KEY (role_code) REFERENCES roles(code)",
				"ALTER TABLE role_permissions ADD FOREIGN KEY (role_code) REFERENCES roles(code)",
				"ALTER TABLE role_permissions ADD FOREIGN KEY (permission_code) REFERENCES permissions(code)",
			} {
				if err := tx.Exec(sql).Error; err != nil {
					return err
				}
			}
			for _, seed := range []func(*gorm.DB) error{campusstore.Seed, accountstore.Seed, governancestore.Seed} {
				if err := seed(tx); err != nil {
					return err
				}
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (1)").Error; err != nil {
				return err
			}
			version = 1
		}
		if version < 2 {
			// Version 2 adds username/password credentials to student accounts.
			if err := accountstore.Migrate(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (2)").Error; err != nil {
				return err
			}
		}
		if version < 3 {
			// Version 3 adds private conversations between a recruitment owner
			// and another student.
			if err := chatstore.Migrate(tx); err != nil {
				return err
			}
			if err := chatstore.AddConstraints(tx); err != nil {
				return err
			}
			if err := chatstore.AddForeignKeys(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (3)").Error; err != nil {
				return err
			}
		}
		if version < 4 {
			if err := governancestore.MigrateFeedback(tx); err != nil {
				return err
			}
			if err := accountstore.GrantFeedbackAccess(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (4)").Error; err != nil {
				return err
			}
		}
		if version < 5 {
			if err := notificationstore.MigrateMail(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (5)").Error; err != nil {
				return err
			}
		}
		if version < 6 {
			if err := chatstore.MigratePrivacy(tx); err != nil {
				return err
			}
			if err := governancestore.MigrateEvidence(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (6)").Error; err != nil {
				return err
			}
		}
		if version < 7 {
			if err := recruitmentstore.MigrateApplications(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (7)").Error; err != nil {
				return err
			}
		}
		if version < 8 {
			if err := recruitmentstore.MigrateResumes(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (8)").Error; err != nil {
				return err
			}
		}
		if version < 9 {
			if err := recruitmentstore.MigrateTemplates(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (9)").Error; err != nil {
				return err
			}
		}
		if version < 10 {
			if err := recruitmentstore.MigrateInvitations(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (10)").Error; err != nil {
				return err
			}
		}
		if version < 11 {
			if err := recruitmentstore.MigrateWaitlists(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (11)").Error; err != nil {
				return err
			}
		}
		if version < 12 {
			if err := recruitmentstore.MigrateFollowing(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (12)").Error; err != nil {
				return err
			}
		}
		if version < 13 {
			if err := recruitmentstore.MigrateCalendar(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (13)").Error; err != nil {
				return err
			}
		}
		if version < 14 {
			if err := governancestore.MigrateObservations(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (14)").Error; err != nil {
				return err
			}
		}
		if version < 15 {
			for _, migrate := range []func(*gorm.DB) error{recruitmentstore.MigrateAdmissions, recruitmentstore.MigratePlaces} {
				if err := migrate(tx); err != nil {
					return err
				}
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (15)").Error; err != nil {
				return err
			}
		}
		if version < 16 {
			if err := recruitmentstore.MigrateSearch(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (16)").Error; err != nil {
				return err
			}
		}
		if version < 17 {
			if err := tx.Exec("ALTER TABLE recruitments ADD COLUMN IF NOT EXISTS contact_mode text NOT NULL DEFAULT 'EXTERNAL'").Error; err != nil {
				return err
			}
			if err := tx.Exec(`ALTER TABLE recruitments ADD CONSTRAINT recruitment_contact_mode CHECK (contact_mode IN ('EXTERNAL','IN_APP'))`).Error; err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (17)").Error; err != nil {
				return err
			}
		}
		if version < 18 {
			if err := recruitmentstore.MigrateRoles(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (18)").Error; err != nil {
				return err
			}
		}
		if version < 19 {
			if err := notificationstore.MigrateTasks(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (19)").Error; err != nil {
				return err
			}
		}
		if version < 20 {
			if err := recruitmentstore.MigrateSeeking(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (20)").Error; err != nil {
				return err
			}
		}
		if version < 21 {
			if err := recruitmentstore.MigrateStartAfter(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (21)").Error; err != nil {
				return err
			}
		}
		if version < 22 {
			if err := tx.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS pending_username text,
 ADD COLUMN IF NOT EXISTS username_request_id bigint,
 ADD COLUMN IF NOT EXISTS username_rejected boolean,
 ADD COLUMN IF NOT EXISTS nickname_next_at timestamptz`).Error; err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (22)").Error; err != nil {
				return err
			}
		}
		if version < 23 {
			if err := campusstore.MigrateRevokedVerifications(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (23)").Error; err != nil {
				return err
			}
		}
		if version < 24 {
			if err := notificationstore.MigrateReviewMail(tx); err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO schema_versions VALUES (24)").Error; err != nil {
				return err
			}
		}
		if err := notificationstore.MigrateReviewQQ(tx); err != nil {
			return err
		}
		return tx.Exec("INSERT INTO schema_versions VALUES (25)").Error
	})
}
