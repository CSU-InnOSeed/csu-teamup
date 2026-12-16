package infrastructure

import "gorm.io/gorm"

// Record loss of a subscription's scope in the transaction that changed it.
// There may be no list read, publication or expiry job before a renewal. A
// version bump also invalidates queued delivery and edits from before the loss.
func migrateSubscriptionScopes(tx *gorm.DB) error {
	for _, ddl := range []string{
		`UPDATE subscriptions s SET review_required=true,version=version+1
 WHERE NOT review_required AND (
  (school_id<>0 AND NOT EXISTS (SELECT 1 FROM active_students i JOIN schools h ON h.id=i.school_id AND h.enabled
    WHERE i.user_id=s.user_id AND i.school_id=s.school_id))
  OR (campus_id<>0 AND NOT EXISTS (SELECT 1 FROM campuses p JOIN cities c ON c.id=p.city_id AND c.enabled
    WHERE p.id=s.campus_id AND p.school_id=s.school_id AND p.enabled))
  OR (city_id<>0 AND NOT EXISTS (SELECT 1 FROM cities WHERE id=s.city_id AND enabled)))`,
		`CREATE OR REPLACE FUNCTION require_subscription_review() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
  IF TG_TABLE_NAME='identities' THEN
   IF TG_OP='DELETE' OR OLD.revoked_at IS NOT NULL OR OLD.valid_until<=statement_timestamp()
     OR NEW.revoked_at IS NOT NULL OR NEW.valid_until<=statement_timestamp() OR OLD.school_id<>NEW.school_id THEN
    UPDATE subscriptions SET review_required=true,version=version+1
     WHERE NOT review_required AND user_id=OLD.user_id AND school_id<>0;
   END IF;
  ELSIF TG_OP='DELETE' OR (OLD.enabled AND NOT NEW.enabled) THEN
   CASE TG_TABLE_NAME
    WHEN 'schools' THEN
     UPDATE subscriptions SET review_required=true,version=version+1 WHERE NOT review_required AND school_id=OLD.id;
    WHEN 'campuses' THEN
     UPDATE subscriptions SET review_required=true,version=version+1 WHERE NOT review_required AND campus_id=OLD.id;
    WHEN 'cities' THEN
     UPDATE subscriptions SET review_required=true,version=version+1 WHERE NOT review_required
      AND (city_id=OLD.id OR campus_id IN (SELECT id FROM campuses WHERE city_id=OLD.id));
   END CASE;
  END IF;
  RETURN NULL;
 END $$`,
		`CREATE OR REPLACE TRIGGER subscription_scope AFTER UPDATE OR DELETE ON identities FOR EACH ROW EXECUTE FUNCTION require_subscription_review()`,
		`CREATE OR REPLACE TRIGGER subscription_scope AFTER UPDATE OF enabled OR DELETE ON schools FOR EACH ROW EXECUTE FUNCTION require_subscription_review()`,
		`CREATE OR REPLACE TRIGGER subscription_scope AFTER UPDATE OF enabled OR DELETE ON campuses FOR EACH ROW EXECUTE FUNCTION require_subscription_review()`,
		`CREATE OR REPLACE TRIGGER subscription_scope AFTER UPDATE OF enabled OR DELETE ON cities FOR EACH ROW EXECUTE FUNCTION require_subscription_review()`,
	} {
		if err := tx.Exec(ddl).Error; err != nil {
			return err
		}
	}
	return nil
}
