-- INVC schema v1. Same CRUD invariants as INV.OS, trimmed to the terminal product.
-- Every ID is AUTOINCREMENT so numbers are NEVER reused: a printed label points at
-- exactly one thing forever.

CREATE TABLE IF NOT EXISTS meta (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- Dewey-style location model: bin is a 4-digit number that encodes where the thing
-- physically is: bin/1000 = department (0-9), (bin/100)%10 = section (0-9).
-- Nothing stores a redundant category: it is always derived from the bin.
CREATE TABLE IF NOT EXISTS depts (
  n     INTEGER PRIMARY KEY CHECK (n BETWEEN 0 AND 9),
  label TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sections (
  code  TEXT PRIMARY KEY,                    -- "11" = dept 1, section 1
  dept  INTEGER NOT NULL REFERENCES depts(n) ON DELETE CASCADE,
  digit INTEGER NOT NULL CHECK (digit BETWEEN 0 AND 9),
  label TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS items (
  cid        INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT    NOT NULL,
  norm       TEXT    NOT NULL DEFAULT '',    -- normalized search haystack
  bin        INTEGER NOT NULL,
  qty        INTEGER NOT NULL DEFAULT 0,
  min        INTEGER NOT NULL DEFAULT 0,
  cost_cents INTEGER NOT NULL DEFAULT 0,    -- unit cost in minor currency units (report/valuation); component value stays in value
  value      TEXT    NOT NULL DEFAULT '',
  pkg        TEXT    NOT NULL DEFAULT '',
  part       TEXT    NOT NULL DEFAULT '',
  supplier   TEXT    NOT NULL DEFAULT '',
  source     TEXT    NOT NULL DEFAULT '',
  link       TEXT    NOT NULL DEFAULT '',
  notes      TEXT    NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  counted_at INTEGER
);

CREATE INDEX IF NOT EXISTS idx_items_bin  ON items(bin);
CREATE INDEX IF NOT EXISTS idx_items_name ON items(name COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_items_bin_qty ON items(bin, qty);
CREATE INDEX IF NOT EXISTS idx_items_low  ON items(bin) WHERE qty <= min;
-- Full-size shop list sorts: satisfy the default shelf order and sort by qty/updated
-- from the index instead of sorting every matching row in a temp B-tree.
CREATE INDEX IF NOT EXISTS idx_items_bin_name ON items(bin, name COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_items_bin_name_cid ON items(bin, name COLLATE NOCASE, cid);
CREATE INDEX IF NOT EXISTS idx_items_qty ON items(qty);
CREATE INDEX IF NOT EXISTS idx_items_updated ON items(updated_at);

-- Multi-location stock (M32): one row per item/bin; rows sum to items.qty and
-- items.bin mirrors the primary (first) location. Rows are maintained atomically
-- with items by store methods so stock/build/count/undo always agree.
CREATE TABLE IF NOT EXISTS item_locations (
  cid INTEGER NOT NULL REFERENCES items(cid) ON DELETE CASCADE,
  bin INTEGER NOT NULL CHECK (bin BETWEEN 0 AND 9999),
  qty INTEGER NOT NULL DEFAULT 0 CHECK (qty >= 0),
  PRIMARY KEY (cid, bin)
);
CREATE INDEX IF NOT EXISTS idx_item_locations_bin ON item_locations(bin);

-- Trigram FTS makes any fragment of 3+ characters an index lookup. Short fragments
-- fall back to LIKE in SQLite queries, so search behavior is identical either way.
CREATE VIRTUAL TABLE IF NOT EXISTS items_fts USING fts5(
  norm,
  content     = 'items',
  content_rowid = 'cid',
  tokenize    = 'trigram'
);

CREATE TRIGGER IF NOT EXISTS items_fts_ai AFTER INSERT ON items BEGIN
  INSERT INTO items_fts(rowid, norm) VALUES (new.cid, new.norm);
END;
CREATE TRIGGER IF NOT EXISTS items_fts_ad AFTER DELETE ON items BEGIN
  INSERT INTO items_fts(items_fts, rowid, norm) VALUES ('delete', old.cid, old.norm);
END;
CREATE TRIGGER IF NOT EXISTS items_fts_au AFTER UPDATE OF norm ON items BEGIN
  INSERT INTO items_fts(items_fts, rowid, norm) VALUES ('delete', old.cid, old.norm);
  INSERT INTO items_fts(rowid, norm) VALUES (new.cid, new.norm);
END;

-- Trigger-maintained shelf counters keep the home/map screen O(number of shelves)
-- regardless of inventory size.
CREATE TABLE IF NOT EXISTS shelf_counts (
  dept  INTEGER NOT NULL,
  digit INTEGER NOT NULL,
  items INTEGER NOT NULL DEFAULT 0,
  qty   INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (dept, digit)
);

-- shelf_counts is derived from physical locations, not merely the primary bin:
-- splitting stock across departments moves both pieces and quantity counters.
CREATE TRIGGER IF NOT EXISTS shelf_ai AFTER INSERT ON item_locations BEGIN
  INSERT INTO shelf_counts(dept, digit, items, qty)
       VALUES (new.bin / 1000, (new.bin / 100) % 10, 1, new.qty)
  ON CONFLICT(dept, digit) DO UPDATE
     SET items = shelf_counts.items + 1,
         qty   = shelf_counts.qty + new.qty;
END;

CREATE TRIGGER IF NOT EXISTS shelf_ad AFTER DELETE ON item_locations BEGIN
  UPDATE shelf_counts
     SET items = items - 1, qty = qty - old.qty
   WHERE dept = old.bin / 1000 AND digit = (old.bin / 100) % 10;
END;

CREATE TRIGGER IF NOT EXISTS shelf_au AFTER UPDATE OF bin, qty ON item_locations BEGIN
  UPDATE shelf_counts
     SET items = items - 1, qty = qty - old.qty
   WHERE dept = old.bin / 1000 AND digit = (old.bin / 100) % 10;
  INSERT INTO shelf_counts(dept, digit, items, qty)
       VALUES (new.bin / 1000, (new.bin / 100) % 10, 1, new.qty)
  ON CONFLICT(dept, digit) DO UPDATE
     SET items = shelf_counts.items + 1,
         qty   = shelf_counts.qty + new.qty;
END;

CREATE TABLE IF NOT EXISTS projects (
  pid        INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT    NOT NULL,
  notes      TEXT    NOT NULL DEFAULT '',
  status     TEXT    NOT NULL DEFAULT 'planning',
  created_at INTEGER NOT NULL,
  active     INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS bom (
  pid INTEGER NOT NULL REFERENCES projects(pid) ON DELETE CASCADE,
  cid INTEGER NOT NULL REFERENCES items(cid)    ON DELETE CASCADE,
  qty INTEGER NOT NULL DEFAULT 1,
  PRIMARY KEY (pid, cid)
);
CREATE INDEX IF NOT EXISTS idx_bom_cid ON bom(cid);

-- Subassemblies: a project can require N copies of another project. No FK
-- cascade on purpose: project delete undo restores the project and keeps its
-- component links (PIDs are permanent in practice); queries join projects.
CREATE TABLE IF NOT EXISTS project_components (
  parent_pid INTEGER NOT NULL,
  child_pid  INTEGER NOT NULL,
  qty        INTEGER NOT NULL DEFAULT 1 CHECK (qty >= 1),
  PRIMARY KEY (parent_pid, child_pid),
  CHECK (parent_pid <> child_pid)
);
CREATE INDEX IF NOT EXISTS idx_project_components_child ON project_components(child_pid);

-- The log IS the undo stack: every mutation writes one row, and entries carrying a
-- non-null undo payload can be reversed in one transaction.
CREATE TABLE IF NOT EXISTS log (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  ts       INTEGER NOT NULL,
  op       TEXT    NOT NULL,
  text     TEXT    NOT NULL,
  cid      INTEGER,
  operator TEXT    NOT NULL DEFAULT '',
  undo     TEXT,                              -- JSON; NULL = not undoable
  redo     TEXT,                              -- JSON saved when undo runs; NULL = no redo
  undone   INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_log_ts   ON log(ts DESC);
CREATE INDEX IF NOT EXISTS idx_log_undo ON log(id DESC) WHERE undo IS NOT NULL AND undone = 0;
-- Item history (inspector/info) and activity filtered by operator should stay index
-- lookups as the audit log grows to hundreds of thousands of rows.
CREATE INDEX IF NOT EXISTS idx_log_cid_id ON log(cid, id DESC);
CREATE INDEX IF NOT EXISTS idx_log_operator_id ON log(operator COLLATE NOCASE, id DESC);

CREATE TABLE IF NOT EXISTS countlog (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  ts       INTEGER NOT NULL,
  cid      INTEGER,
  expected INTEGER NOT NULL,
  actual   INTEGER NOT NULL,
  scope    TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_countlog_ts ON countlog(ts DESC);
CREATE INDEX IF NOT EXISTS idx_countlog_cid_ts ON countlog(cid, ts DESC);

-- Stored component photos live in their own table so listing items never drags
-- image bytes into memory. Deliberately no ON DELETE CASCADE: deleting/merging an
-- item keeps the blob keyed by its permanent CID so undo restores the item AND its
-- photo; C-IDs are never reused, so an orphan photo can never attach to a new item.
CREATE TABLE IF NOT EXISTS photos (
  cid      INTEGER PRIMARY KEY,
  mime     TEXT    NOT NULL DEFAULT 'image/jpeg',
  data     BLOB    NOT NULL,
  added_at INTEGER NOT NULL
);

-- Reminders and phone web-push subscriptions (M30 notifications).
CREATE TABLE IF NOT EXISTS reminders (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  cid        INTEGER,
  text       TEXT    NOT NULL,
  due_at     INTEGER NOT NULL,
  done_at    INTEGER,
  notified_at INTEGER,
  created_at INTEGER NOT NULL,
  operator   TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_reminders_due ON reminders(due_at, done_at);
CREATE TABLE IF NOT EXISTS push_subscriptions (
  endpoint  TEXT PRIMARY KEY,
  p256dh    TEXT NOT NULL,
  auth      TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  last_ok_at INTEGER,
  last_err   TEXT NOT NULL DEFAULT ''
);

-- Multiple attachments/datasheets per item. No FK cascade: like photos, keeping
-- rows keyed by permanent CID lets item delete/merge undo restore the links.
-- pid > 0 links a project doc/drawing (gallery) instead of an item; cid is 0
-- for project docs. Both reuse the same allowlist/size checks and undo logs.
CREATE TABLE IF NOT EXISTS attachments (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  cid      INTEGER NOT NULL DEFAULT 0,
  pid      INTEGER NOT NULL DEFAULT 0,
  name     TEXT    NOT NULL,
  mime     TEXT    NOT NULL,
  bytes    INTEGER NOT NULL,
  data     BLOB    NOT NULL,
  added_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_attachments_cid ON attachments(cid, id);

-- Alternates/substitute parts (M32). Directed: C-001 may use C-002 in a build
-- shortage; listing/removing is explicit and undoable.
CREATE TABLE IF NOT EXISTS item_alternates (
  cid     INTEGER NOT NULL,
  alt_cid INTEGER NOT NULL,
  PRIMARY KEY (cid, alt_cid),
  CHECK (cid <> alt_cid)
);

-- Scoped API tokens (M33). Only the SHA-256 of the high-entropy token is stored;
-- the plaintext is shown once at creation and never logged. The static --token
-- remains an admin credential. Roles: readonly (GET/scan), editor (writes except
-- admin operations), admin (everything).
CREATE TABLE IF NOT EXISTS api_tokens (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT    NOT NULL,
  role       TEXT    NOT NULL CHECK (role IN ('readonly','editor','admin')),
  token_hash TEXT    NOT NULL UNIQUE,
  created_at INTEGER NOT NULL,
  revoked_at INTEGER
);


-- Custom fields and tags (M34). Definitions are explicit so the workshop can
-- label extra attributes without schema-per-shop columns; item values/tags are
-- keyed by permanent CID (no FK cascade so delete/undo restores them intact).
CREATE TABLE IF NOT EXISTS custom_fields (
  key        TEXT PRIMARY KEY,
  label      TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS item_fields (
  cid   INTEGER NOT NULL,
  key   TEXT    NOT NULL,
  value TEXT    NOT NULL,
  PRIMARY KEY (cid, key)
);
CREATE INDEX IF NOT EXISTS idx_item_fields_key ON item_fields(key);
CREATE TABLE IF NOT EXISTS item_tags (
  cid INTEGER NOT NULL,
  tag TEXT    NOT NULL,
  PRIMARY KEY (cid, tag)
);
CREATE INDEX IF NOT EXISTS idx_item_tags_tag ON item_tags(tag);

-- Live-sync revision. The log is the single write path for inventory mutations
-- (including undo/redo UPDATEs), so triggers bump this one-row counter atomically;
-- SetMeta bumps it too for shop/UI settings. Browser clients poll
-- GET /api/v1/revision (O(1)) and refresh their visible view when it changes.
CREATE TABLE IF NOT EXISTS sync_state (
  id       INTEGER PRIMARY KEY CHECK (id = 1),
  revision INTEGER NOT NULL DEFAULT 0
);
INSERT OR IGNORE INTO sync_state(id, revision) VALUES (1, 0);
CREATE TRIGGER IF NOT EXISTS sync_log_ai AFTER INSERT ON log BEGIN
  UPDATE sync_state SET revision = revision + 1 WHERE id = 1;
END;
CREATE TRIGGER IF NOT EXISTS sync_log_au AFTER UPDATE ON log BEGIN
  UPDATE sync_state SET revision = revision + 1 WHERE id = 1;
END;
