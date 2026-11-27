CREATE TABLE IF NOT EXISTS plugin_mutations (
    group_id TEXT NOT NULL REFERENCES groups(id),
    actor TEXT NOT NULL REFERENCES users(id),
    operation TEXT NOT NULL,
    target TEXT NOT NULL,
    active INTEGER NOT NULL,
    PRIMARY KEY(group_id,actor,operation)
);
