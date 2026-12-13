CREATE TABLE IF NOT EXISTS archive_posts (
    id INTEGER PRIMARY KEY,
    channel_id TEXT NOT NULL,
    key_kind TEXT NOT NULL CHECK(key_kind IN ('album','message')),
    source_id INTEGER NOT NULL,
    UNIQUE(channel_id,key_kind,source_id)
);
CREATE TABLE IF NOT EXISTS archive_messages (
    channel_id TEXT NOT NULL,
    message_id INTEGER NOT NULL,
    post_id INTEGER NOT NULL REFERENCES archive_posts(id),
    PRIMARY KEY(channel_id,message_id)
);
CREATE INDEX IF NOT EXISTS archive_messages_post ON archive_messages(post_id);
CREATE TABLE IF NOT EXISTS archive_files (
    sha256 TEXT PRIMARY KEY NOT NULL,
    byte_size INTEGER NOT NULL CHECK(byte_size >= 0)
);
CREATE TABLE IF NOT EXISTS archive_message_clocks (
    channel_id TEXT NOT NULL,
    message_id INTEGER NOT NULL,
    observed_source_date INTEGER NOT NULL,
    source_pts INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY(channel_id,message_id)
);
CREATE TABLE IF NOT EXISTS archive_snapshots (
    id INTEGER PRIMARY KEY,
    post_id INTEGER NOT NULL REFERENCES archive_posts(id),
    observed_at INTEGER NOT NULL,
    source_date INTEGER NOT NULL,
    is_current INTEGER NOT NULL CHECK(is_current IN (0,1))
);
CREATE UNIQUE INDEX IF NOT EXISTS archive_current ON archive_snapshots(post_id) WHERE is_current=1;
CREATE TABLE IF NOT EXISTS archive_pending_media (
    channel_id TEXT NOT NULL, message_id INTEGER NOT NULL, media_id TEXT NOT NULL,
    account_id TEXT NOT NULL, body BLOB NOT NULL, retry_at INTEGER NOT NULL,
    PRIMARY KEY(channel_id,message_id,media_id)
);
CREATE INDEX IF NOT EXISTS archive_versions ON archive_snapshots(post_id,id DESC);
CREATE TABLE IF NOT EXISTS archive_items (
    snapshot_id INTEGER NOT NULL REFERENCES archive_snapshots(id) ON DELETE CASCADE,
    message_id INTEGER NOT NULL,
    caption TEXT NOT NULL,
    media_kind TEXT NOT NULL,
    media_id TEXT NOT NULL,
    file_sha256 TEXT REFERENCES archive_files(sha256),
    PRIMARY KEY(snapshot_id,message_id)
);
CREATE TABLE IF NOT EXISTS telegram_publication_dates (
 channel_id TEXT NOT NULL, message_id INTEGER NOT NULL,
 published_at INTEGER NOT NULL CHECK(published_at>0),
 PRIMARY KEY(channel_id,message_id)
);
