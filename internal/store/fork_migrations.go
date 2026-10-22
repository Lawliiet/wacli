package store

import "fmt"

// Stores written by the 0.21-based fork build recorded chat lists as migration
// 30 and media auto downloads as 31. Upstream has since assigned 30-33 to the
// retrieval, change journal, receipt revision and auto-unarchive migrations,
// and the runner skips any version that already has a row, so those two
// markers would make upstream's 30 and 31 look applied when they never ran.
//
// Move only those exact markers to the fork's new numbers (34 and 35). The
// tables they created are left as they are; 34 and 35 are idempotent and
// confirm them. Upstream's 30 and 31 then run as for any store coming from 29.
// An unrelated row under 34 or 35 is never overwritten.
func reconcileForkMigrations(d *DB) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return fmt.Errorf("begin fork migration reconciliation: %w", err)
	}
	defer tx.Rollback()
	var legacy int
	if err = tx.QueryRow(`SELECT count(*) FROM schema_migrations
 WHERE (version=30 AND name='chat lists') OR (version=31 AND name='media auto downloads')`).Scan(&legacy); err != nil {
		return fmt.Errorf("inspect fork migrations: %w", err)
	}
	if legacy == 0 {
		return tx.Commit()
	}
	var conflicts int
	if err = tx.QueryRow(`SELECT count(*) FROM schema_migrations WHERE
 (version=34 AND name!='chat lists') OR (version=35 AND name!='media auto downloads')`).Scan(&conflicts); err != nil {
		return fmt.Errorf("inspect fork migration conflicts: %w", err)
	}
	if conflicts != 0 {
		return fmt.Errorf("cannot reconcile fork migrations: versions 34 or 35 are owned by another migration")
	}
	if _, err = tx.Exec(`
 INSERT OR IGNORE INTO schema_migrations(version,name,applied_at)
 SELECT 34,name,applied_at FROM schema_migrations WHERE version=30 AND name='chat lists';
 DELETE FROM schema_migrations WHERE version=30 AND name='chat lists';
 INSERT OR IGNORE INTO schema_migrations(version,name,applied_at)
 SELECT 35,name,applied_at FROM schema_migrations WHERE version=31 AND name='media auto downloads';
 DELETE FROM schema_migrations WHERE version=31 AND name='media auto downloads';`); err != nil {
		return fmt.Errorf("reconcile fork migration markers: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit fork migration reconciliation: %w", err)
	}
	return nil
}
