package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpenMigratesLegacyProviderCategoryConstraint(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), `legacy.db`)
	legacy, err := sql.Open(`sqlite`, dbPath)
	if err != nil {
		t.Fatalf(`open legacy db: %v`, err)
	}
	_, err = legacy.Exec(`CREATE TABLE providers (
		id INTEGER PRIMARY KEY AUTOINCREMENT, slug TEXT NOT NULL UNIQUE, name TEXT NOT NULL, category TEXT NOT NULL CHECK(category IN ('free','paid')),
		badge_zh TEXT NOT NULL DEFAULT '', badge_en TEXT NOT NULL DEFAULT '', icon_text TEXT NOT NULL DEFAULT '', icon_url TEXT NOT NULL DEFAULT '',
		summary_zh TEXT NOT NULL DEFAULT '', summary_en TEXT NOT NULL DEFAULT '', login_tip_zh TEXT NOT NULL DEFAULT '', login_tip_en TEXT NOT NULL DEFAULT '',
		models_json TEXT NOT NULL DEFAULT '[]', quota_title_zh TEXT NOT NULL DEFAULT '', quota_title_en TEXT NOT NULL DEFAULT '',
		welcome_bonus_zh TEXT NOT NULL DEFAULT '', welcome_bonus_en TEXT NOT NULL DEFAULT '', footnote_zh TEXT NOT NULL DEFAULT '', footnote_en TEXT NOT NULL DEFAULT '',
		promo_code TEXT NOT NULL DEFAULT '', promo_note_zh TEXT NOT NULL DEFAULT '', promo_note_en TEXT NOT NULL DEFAULT '',
		target_url TEXT NOT NULL, cta_text_zh TEXT NOT NULL DEFAULT '', cta_text_en TEXT NOT NULL DEFAULT '', sort_order INTEGER NOT NULL DEFAULT 0,
		is_published INTEGER NOT NULL DEFAULT 1, click_count INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL
	);
	INSERT INTO providers(slug,name,category,target_url,updated_at) VALUES('legacy-free','Legacy Free','free','https://example.test','2026-12-23T00:00:00Z');`)
	_ = legacy.Close()
	if err != nil {
		t.Fatalf(`seed legacy schema: %v`, err)
	}

	migrated, err := Open(dbPath)
	if err != nil {
		t.Fatalf(`open migrated db: %v`, err)
	}
	defer migrated.Close()

	var catCount int
	if err := migrated.QueryRow(`SELECT COUNT(*) FROM categories`).Scan(&catCount); err != nil || catCount < 2 {
		t.Fatalf(`categories count = %d, err = %v`, catCount, err)
	}
	if _, err := migrated.Exec(`INSERT INTO providers(slug,name,category,target_url,updated_at) VALUES('custom-one','Custom One','trial','https://example.test/trial','2026-12-23T00:00:00Z')`); err != nil {
		t.Fatalf(`insert custom category provider after migration: %v`, err)
	}
}
