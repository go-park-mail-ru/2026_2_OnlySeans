BEGIN;
DO $$ BEGIN IF EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relname='film_release' AND c.relkind='r') THEN
 ALTER TABLE film_release ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT now();
 ALTER TABLE film_release ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
END IF; END $$;
ALTER TABLE role ADD COLUMN IF NOT EXISTS title text;
ALTER TABLE role ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE role ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
UPDATE role SET title=CASE code WHEN 'reader' THEN 'читатель' WHEN 'moderator' THEN 'модератор' WHEN 'editor' THEN 'редактор каталога' WHEN 'admin' THEN 'администратор' ELSE code END WHERE title IS NULL;
ALTER TABLE role ALTER COLUMN title SET NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS role_title_key ON role(title);
CREATE TABLE IF NOT EXISTS permission(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,code text NOT NULL UNIQUE,title text NOT NULL UNIQUE,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS role_permission(role_id bigint NOT NULL REFERENCES role(id) ON DELETE CASCADE,permission_id bigint NOT NULL REFERENCES permission(id) ON DELETE CASCADE,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(role_id,permission_id));
COMMIT;
