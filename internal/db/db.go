// Package db opens the SQLite database and applies schema migrations.
package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// migrations are applied in order; the index+1 is stored in PRAGMA user_version.
var migrations = []string{
	`
CREATE TABLE users(
  id         INTEGER PRIMARY KEY,
  username   TEXT NOT NULL UNIQUE COLLATE NOCASE,
  pass_hash  TEXT NOT NULL,
  role       TEXT NOT NULL DEFAULT 'user',
  prefs      TEXT NOT NULL DEFAULT '{}',
  created_at INTEGER NOT NULL
);
CREATE TABLE sessions(
  token_hash TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL
);
CREATE TABLE manga(
  id           INTEGER PRIMARY KEY,
  source       TEXT NOT NULL,
  ref          TEXT NOT NULL,
  title        TEXT NOT NULL,
  cover_ref    TEXT NOT NULL DEFAULT '',
  description  TEXT NOT NULL DEFAULT '',
  author       TEXT NOT NULL DEFAULT '',
  artist       TEXT NOT NULL DEFAULT '',
  status       TEXT NOT NULL DEFAULT '',
  genres       TEXT NOT NULL DEFAULT '[]',
  adult        INTEGER NOT NULL DEFAULT 0,
  details_at   INTEGER NOT NULL DEFAULT 0,
  chapters_at  INTEGER NOT NULL DEFAULT 0,
  synced_langs TEXT NOT NULL DEFAULT '',
  UNIQUE(source, ref)
);
CREATE INDEX manga_title ON manga(title COLLATE NOCASE);
CREATE TABLE chapters(
  id           INTEGER PRIMARY KEY,
  manga_id     INTEGER NOT NULL REFERENCES manga(id) ON DELETE CASCADE,
  ref          TEXT NOT NULL,
  title        TEXT NOT NULL DEFAULT '',
  number       REAL NOT NULL DEFAULT 0,
  volume       TEXT NOT NULL DEFAULT '',
  lang         TEXT NOT NULL DEFAULT '',
  scanlator    TEXT NOT NULL DEFAULT '',
  published_at INTEGER NOT NULL DEFAULT 0,
  page_count   INTEGER NOT NULL DEFAULT 0,
  UNIQUE(manga_id, ref)
);
CREATE INDEX chapters_manga ON chapters(manga_id, number);
-- A user's library. zone separates normal content from +18 content.
CREATE TABLE library(
  user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  manga_id INTEGER NOT NULL REFERENCES manga(id) ON DELETE CASCADE,
  zone     TEXT NOT NULL DEFAULT 'normal' CHECK(zone IN ('normal','adult')),
  added_at INTEGER NOT NULL,
  PRIMARY KEY(user_id, manga_id)
);
CREATE INDEX library_zone ON library(user_id, zone);
CREATE TABLE progress(
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  chapter_id INTEGER NOT NULL REFERENCES chapters(id) ON DELETE CASCADE,
  page       INTEGER NOT NULL DEFAULT 0,
  read       INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY(user_id, chapter_id)
);
CREATE INDEX progress_recent ON progress(user_id, updated_at DESC);
CREATE TABLE downloads(
  chapter_id INTEGER PRIMARY KEY REFERENCES chapters(id) ON DELETE CASCADE,
  status     TEXT NOT NULL,
  pages      INTEGER NOT NULL DEFAULT 0,
  total      INTEGER NOT NULL DEFAULT 0,
  error      TEXT NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL
);
-- Same series found in another source (used for "continue in another source").
CREATE TABLE manga_alts(
  manga_id INTEGER NOT NULL REFERENCES manga(id) ON DELETE CASCADE,
  alt_id   INTEGER NOT NULL REFERENCES manga(id) ON DELETE CASCADE,
  score    REAL NOT NULL,
  PRIMARY KEY(manga_id, alt_id)
);
`,
	// 2: new-chapter notifications, per-title notify / auto-download switches.
	`
ALTER TABLE library ADD COLUMN notify  INTEGER NOT NULL DEFAULT 1;
ALTER TABLE library ADD COLUMN auto_dl INTEGER NOT NULL DEFAULT 0;
CREATE TABLE notifications(
  id         INTEGER PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  manga_id   INTEGER NOT NULL REFERENCES manga(id) ON DELETE CASCADE,
  chapter_id INTEGER NOT NULL DEFAULT 0,
  count      INTEGER NOT NULL DEFAULT 1,
  first_num  REAL NOT NULL DEFAULT 0,
  last_num   REAL NOT NULL DEFAULT 0,
  state      TEXT NOT NULL DEFAULT 'new' CHECK(state IN ('new','read','archived')),
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX notif_user ON notifications(user_id, state, updated_at DESC);
`,
	// 3: reading shelf chosen by the reader (auto = derived from progress).
	`ALTER TABLE library ADD COLUMN status TEXT NOT NULL DEFAULT 'auto';`,
	// 4: personal collections (custom lists).
	`
CREATE TABLE collections(
  id         INTEGER PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name       TEXT NOT NULL COLLATE NOCASE,
  created_at INTEGER NOT NULL,
  UNIQUE(user_id, name)
);
CREATE TABLE collection_items(
  collection_id INTEGER NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
  manga_id      INTEGER NOT NULL REFERENCES manga(id) ON DELETE CASCADE,
  added_at      INTEGER NOT NULL,
  PRIMARY KEY(collection_id, manga_id)
);
`,
	// 5: e-mail verification for self-registered accounts.
	`
ALTER TABLE users ADD COLUMN email TEXT;
ALTER TABLE users ADD COLUMN email_verified INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX users_email ON users(lower(email)) WHERE email IS NOT NULL;
CREATE TABLE email_tokens(
  token_hash TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL
);
`,
	// 6: password-reset links.
	`
CREATE TABLE password_tokens(
  token_hash TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL
);
`,
	// 7: change of e-mail address (the link confirms the new address).
	`
ALTER TABLE email_tokens ADD COLUMN new_email TEXT;
`,
	// 8: registro de acciones del panel de administración.
	`
CREATE TABLE admin_log(
  id INTEGER PRIMARY KEY,
  at INTEGER NOT NULL,
  admin TEXT NOT NULL,
  action TEXT NOT NULL,
  target TEXT NOT NULL DEFAULT ''
);
CREATE INDEX admin_log_at ON admin_log(at DESC);
`,
	// 9: racha de días que cada usuario ha entrado.
	`
ALTER TABLE users ADD COLUMN visit_streak INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN visit_best INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN visit_last TEXT NOT NULL DEFAULT '';
`,
	// 10: aviso por correo de capítulos nuevos (opcional por usuario).
	`
ALTER TABLE users ADD COLUMN mail_notify INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN digest_at INTEGER NOT NULL DEFAULT 0;
`,
	// Record explicit source switches without moving or deleting reading progress.
	`
CREATE TABLE reader_fallback (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  origin_id INTEGER NOT NULL REFERENCES chapters(id) ON DELETE CASCADE,
  backup_id INTEGER NOT NULL REFERENCES chapters(id) ON DELETE CASCADE,
  PRIMARY KEY(user_id, origin_id, backup_id),
  CHECK(origin_id <> backup_id)
);
CREATE INDEX reader_fallback_backup ON reader_fallback(user_id,backup_id);
`,
}

// Open opens (creating if needed) the database at path and migrates it.
func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(8000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	d.SetMaxOpenConns(8)
	if err := migrate(d); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func migrate(d *sql.DB) error {
	var v int
	if err := d.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		tx, err := d.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
