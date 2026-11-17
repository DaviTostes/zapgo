-- Esquema inicial do app (M0).
-- Timestamps são Unix em milissegundos.

CREATE TABLE IF NOT EXISTS contacts (
    jid               TEXT PRIMARY KEY,
    lid               TEXT,
    phone             TEXT,
    push_name         TEXT NOT NULL DEFAULT '',
    full_name         TEXT NOT NULL DEFAULT '',
    business_name     TEXT NOT NULL DEFAULT '',
    avatar_id         TEXT,
    avatar_path       TEXT,
    avatar_updated_at INTEGER NOT NULL DEFAULT 0,
    updated_at        INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS chats (
    jid             TEXT PRIMARY KEY,
    name            TEXT NOT NULL DEFAULT '',
    kind            TEXT NOT NULL DEFAULT 'dm' CHECK (kind IN ('dm', 'group', 'newsletter')),
    last_message_id TEXT,
    last_message_at INTEGER NOT NULL DEFAULT 0,
    preview         TEXT NOT NULL DEFAULT '',
    unread_count    INTEGER NOT NULL DEFAULT 0,
    archived        INTEGER NOT NULL DEFAULT 0,
    pinned          INTEGER NOT NULL DEFAULT 0,
    muted_until     INTEGER NOT NULL DEFAULT 0,
    draft           TEXT NOT NULL DEFAULT '',
    updated_at      INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_chats_order
    ON chats (pinned DESC, last_message_at DESC);

CREATE TABLE IF NOT EXISTS messages (
    id                   TEXT PRIMARY KEY,
    chat_jid             TEXT NOT NULL,
    sender_jid           TEXT NOT NULL DEFAULT '',
    from_me              INTEGER NOT NULL DEFAULT 0,
    ts                   INTEGER NOT NULL DEFAULT 0,
    kind                 TEXT NOT NULL DEFAULT 'text',
    text                 TEXT NOT NULL DEFAULT '',
    caption              TEXT NOT NULL DEFAULT '',
    quoted_id            TEXT,
    edited_at            INTEGER NOT NULL DEFAULT 0,
    revoked              INTEGER NOT NULL DEFAULT 0,
    deleted_local        INTEGER NOT NULL DEFAULT 0,
    view_once            INTEGER NOT NULL DEFAULT 0,
    ephemeral_expires_at INTEGER NOT NULL DEFAULT 0,
    status               TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_messages_chat_ts
    ON messages (chat_jid, ts DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_messages_ts
    ON messages (ts DESC);

CREATE TABLE IF NOT EXISTS message_media (
    message_id      TEXT PRIMARY KEY,
    mime            TEXT,
    file_name       TEXT,
    size            INTEGER NOT NULL DEFAULT 0,
    width           INTEGER NOT NULL DEFAULT 0,
    height          INTEGER NOT NULL DEFAULT 0,
    duration_ms     INTEGER NOT NULL DEFAULT 0,
    path            TEXT,
    thumb_path      TEXT,
    downloaded      INTEGER NOT NULL DEFAULT 0,
    media_key       BLOB,
    direct_path     TEXT,
    file_sha256     BLOB,
    file_enc_sha256 BLOB
);

CREATE TABLE IF NOT EXISTS receipts (
    message_id TEXT NOT NULL,
    jid        TEXT NOT NULL,
    type       TEXT NOT NULL,
    ts         INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (message_id, jid, type)
);

CREATE TABLE IF NOT EXISTS reactions (
    message_id TEXT NOT NULL,
    sender_jid TEXT NOT NULL,
    emoji      TEXT NOT NULL,
    ts         INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (message_id, sender_jid)
);

CREATE TABLE IF NOT EXISTS groups (
    jid         TEXT PRIMARY KEY,
    name        TEXT NOT NULL DEFAULT '',
    topic       TEXT NOT NULL DEFAULT '',
    owner_jid   TEXT,
    created_at  INTEGER NOT NULL DEFAULT 0,
    announce    INTEGER NOT NULL DEFAULT 0,
    locked      INTEGER NOT NULL DEFAULT 0,
    invite_code TEXT,
    avatar_id   TEXT,
    avatar_path TEXT
);

CREATE TABLE IF NOT EXISTS group_participants (
    group_jid TEXT NOT NULL,
    jid       TEXT NOT NULL,
    role      TEXT NOT NULL DEFAULT 'member',
    joined_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (group_jid, jid)
);

CREATE TABLE IF NOT EXISTS mentions (
    message_id TEXT NOT NULL,
    jid        TEXT NOT NULL,
    PRIMARY KEY (message_id, jid)
);

CREATE TABLE IF NOT EXISTS stars (
    message_id TEXT PRIMARY KEY,
    ts         INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS calls (
    id          TEXT PRIMARY KEY,
    peer_jid    TEXT NOT NULL DEFAULT '',
    direction   TEXT NOT NULL DEFAULT 'in' CHECK (direction IN ('in', 'out')),
    media       TEXT NOT NULL DEFAULT 'audio' CHECK (media IN ('audio', 'video')),
    status      TEXT NOT NULL DEFAULT '',
    started_at  INTEGER NOT NULL DEFAULT 0,
    ended_at    INTEGER NOT NULL DEFAULT 0,
    duration_ms INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_calls_started
    ON calls (started_at DESC);

CREATE TABLE IF NOT EXISTS sync_state (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT ''
);

-- Busca cheia (FTS5). Requer a build tag sqlite_fts5.
CREATE VIRTUAL TABLE IF NOT EXISTS messages_fts USING fts5 (
    text,
    caption,
    chat_jid UNINDEXED,
    message_id UNINDEXED,
    tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER IF NOT EXISTS messages_fts_ai AFTER INSERT ON messages BEGIN
    INSERT INTO messages_fts (rowid, text, caption, chat_jid, message_id)
    VALUES (new.rowid, new.text, new.caption, new.chat_jid, new.id);
END;

CREATE TRIGGER IF NOT EXISTS messages_fts_ad AFTER DELETE ON messages BEGIN
    DELETE FROM messages_fts WHERE rowid = old.rowid;
END;

CREATE TRIGGER IF NOT EXISTS messages_fts_au AFTER UPDATE ON messages BEGIN
    DELETE FROM messages_fts WHERE rowid = old.rowid;
    INSERT INTO messages_fts (rowid, text, caption, chat_jid, message_id)
    VALUES (new.rowid, new.text, new.caption, new.chat_jid, new.id);
END;
