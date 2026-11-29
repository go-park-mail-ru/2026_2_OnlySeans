BEGIN;

INSERT INTO role (code, title)
VALUES ('reader', 'читатель'),
       ('moderator', 'модератор'),
       ('editor', 'редактор каталога'),
       ('admin', 'администратор') ON CONFLICT (code) DO NOTHING;

INSERT INTO permission (code, title)
VALUES ('review.write', 'писать рецензии'),
       ('review.moderate', 'модерировать рецензии'),
       ('message.moderate', 'модерировать сообщения чата'),
       ('catalog.edit', 'править каталог фильмов'),
       ('file.upload', 'загружать файлы'),
       ('account.manage', 'управлять учётными записями') ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permission (role_id, permission_id)
SELECT r.id, p.id
  FROM role AS r, permission AS p
 WHERE r.code = 'reader' AND p.code = 'review.write' ON CONFLICT DO NOTHING;

INSERT INTO role_permission (role_id, permission_id)
SELECT r.id, p.id
  FROM role AS r, permission AS p
 WHERE r.code = 'moderator'
   AND p.code IN ('review.write', 'review.moderate', 'message.moderate') ON CONFLICT DO NOTHING;

INSERT INTO role_permission (role_id, permission_id)
SELECT r.id, p.id
  FROM role AS r, permission AS p
 WHERE r.code = 'editor'
   AND p.code IN ('review.write', 'catalog.edit', 'file.upload') ON CONFLICT DO NOTHING;

INSERT INTO role_permission (role_id, permission_id)
SELECT r.id, p.id FROM role AS r, permission AS p WHERE r.code = 'admin' ON CONFLICT DO NOTHING;

COMMIT;
