CREATE TABLE IF NOT EXISTS calendar_schema_migrations(version integer PRIMARY KEY,applied_at timestamptz NOT NULL DEFAULT now());
INSERT INTO calendar_schema_migrations(version) VALUES(19),(21),(22),(23),(24),(25),(26),(27),(28),(29),(30),(31),(32),(33),(34),(35),(36),(37),(38),(39),(40),(41),(42) ON CONFLICT DO NOTHING;
