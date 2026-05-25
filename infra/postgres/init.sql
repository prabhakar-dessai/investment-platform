-- Runs once on first container start.
-- Creates one database per service; each service owns its own schema inside.

CREATE DATABASE simulation;
CREATE DATABASE version;
CREATE DATABASE compute;
