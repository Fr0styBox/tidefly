package database

import "gorm.io/gorm"

// hashRegistrationTokens replaces the plaintext token column of older
// installations with hashes, so tokens already handed out keep working.
func hashRegistrationTokens(db *gorm.DB) error {
	const table = "worker_registration_tokens"
	if !db.Migrator().HasColumn(table, "token") {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, stmt := range []string{
			"ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS token_hash varchar(64)",
			"UPDATE worker_registration_tokens SET token_hash = encode(sha256(convert_to(token, 'UTF8')), 'hex')",
			"ALTER TABLE worker_registration_tokens DROP COLUMN token",
		} {
			if err := tx.Exec(stmt).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
