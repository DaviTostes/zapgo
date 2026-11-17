CREATE TABLE IF NOT EXISTS sticker_favorites (
    hash            TEXT PRIMARY KEY,
    path            TEXT NOT NULL DEFAULT '',
    mimetype        TEXT NOT NULL DEFAULT '',
    width           INTEGER NOT NULL DEFAULT 0,
    height          INTEGER NOT NULL DEFAULT 0,
    animated        INTEGER NOT NULL DEFAULT 0,
    lottie          INTEGER NOT NULL DEFAULT 0,
    media_key       BLOB,
    direct_path     TEXT NOT NULL DEFAULT '',
    file_sha256     BLOB,
    file_enc_sha256 BLOB,
    favorite        INTEGER NOT NULL DEFAULT 1,
    updated_at      INTEGER NOT NULL DEFAULT 0
);
