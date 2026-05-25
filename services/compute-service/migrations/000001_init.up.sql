CREATE SCHEMA IF NOT EXISTS compute;

CREATE TABLE IF NOT EXISTS compute.jobs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    simulation_id     UUID NOT NULL,
    entity_id         UUID NOT NULL,
    entity_type       TEXT NOT NULL,
    status            TEXT NOT NULL DEFAULT 'pending',
    priority          INT  NOT NULL DEFAULT 0,
    input_version_ids TEXT[] NOT NULL DEFAULT '{}',
    output_version_id TEXT NOT NULL DEFAULT '',
    error             TEXT NOT NULL DEFAULT '',
    retry_count       INT  NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
