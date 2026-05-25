CREATE SCHEMA IF NOT EXISTS version;

CREATE TABLE IF NOT EXISTS version.versions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    simulation_id UUID NOT NULL,
    entity_id     UUID NOT NULL,
    version       TEXT NOT NULL,
    hash          TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (simulation_id, version)
);

CREATE TABLE IF NOT EXISTS version.entity_data (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    version_id    UUID NOT NULL REFERENCES version.versions(id),
    entity_id     UUID NOT NULL,
    simulation_id UUID NOT NULL,
    version       TEXT NOT NULL,
    key           TEXT NOT NULL,
    value         JSONB NOT NULL,
    change_type   TEXT NOT NULL DEFAULT 'snapshot',
    base_version  TEXT,
    hash          TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
