CREATE TABLE IF NOT EXISTS plugin_codes (
    group_id TEXT NOT NULL REFERENCES groups(id),
    device_id TEXT NOT NULL REFERENCES devices(id),
    hash TEXT NOT NULL,
    expires INTEGER NOT NULL,
    PRIMARY KEY(group_id,device_id)
);
