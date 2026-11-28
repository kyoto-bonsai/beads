-- Ignored migration 0032: ensure wisps.no_history and wisps.started_at exist
-- on every clone (gastownhall/beads#8392).
--
-- wisps is dolt-ignored (migration 0019), so its schema is clone-local. A
-- clone keeps the wisps shape its creator built (from 2026-04-06 to
-- 2026-04-14 the WispsTableSchema constant built it without started_at; see
-- ensureWispsLateColumns), and the #6080 pre-migration repair adds the
-- missing columns only while main 0053 is pending.
-- A clone that pulls a schema_migrations cursor another clone already moved
-- past 0053 adopts that cursor and never reaches the repair, and every wisp
-- write or read that names either column then fails with Error 1054. Same
-- mechanism, same shape, same fix as ignored/0013 (wisps.row_lock), ignored/0020
-- (wisps.storage_class), ignored/0027 (wisps.current_revision) and ignored/0029
-- (wisps.arrival_seq): the ignored cursor is clone-local, so every clone runs
-- this file once.
--
-- Each step is guarded: a no-op where the column already exists (ignored/0001,
-- main 0023/0027 and the #6080 repair all add it), and on a clone with no
-- local wisps table yet. Definitions match ignored/0001, 0023/0027 and the
-- #6080 repair: no_history TINYINT(1) DEFAULT 0, started_at DATETIME.
SET @needs_add = IF(
    (SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES
        WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'wisps') > 0
    AND
    (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
        WHERE TABLE_SCHEMA = DATABASE()
          AND TABLE_NAME = 'wisps'
          AND COLUMN_NAME = 'no_history') = 0,
    1, 0
);
SET @sql = IF(@needs_add = 1,
    'ALTER TABLE wisps ADD COLUMN no_history TINYINT(1) DEFAULT 0',
    'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @needs_add = IF(
    (SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES
        WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'wisps') > 0
    AND
    (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
        WHERE TABLE_SCHEMA = DATABASE()
          AND TABLE_NAME = 'wisps'
          AND COLUMN_NAME = 'started_at') = 0,
    1, 0
);
SET @sql = IF(@needs_add = 1,
    'ALTER TABLE wisps ADD COLUMN started_at DATETIME',
    'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;
