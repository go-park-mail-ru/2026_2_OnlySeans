package repository

const listDiscussionThreadsQuery = `
 SELECT json_build_object(
    'id', d.id::text,
    'topic', d.topic,
    'created', floor(extract(epoch FROM d.created_at) * 1000),
    'film', json_build_object(
        'id', f.id,
        'title', f.title,
        'year', f.production_year
    ),
    'rating', (SELECT count(*) FROM discussion_like WHERE discussion_id = d.id),
    'participated', EXISTS (
        SELECT FROM discussion_message
        WHERE discussion_id = d.id AND account_id = $3 AND deleted_at IS NULL
    ),
    'liked', EXISTS (
        SELECT FROM discussion_like WHERE discussion_id = d.id AND account_id = $3
    ),
    'count', (
        SELECT count(*) FROM discussion_message
        WHERE discussion_id = d.id AND deleted_at IS NULL
    ),
    'last', json_build_object(
        'text', m.message_text,
        'author', CASE WHEN COALESCE(a.is_private, false) THEN 'Анонимный пользователь' ELSE a.username END,
        'created', floor(extract(epoch FROM m.created_at) * 1000)
    )
 )
 FROM film_discussion d
 JOIN film f ON f.id = d.film_id
 JOIN LATERAL (
    SELECT account_id, message_text, created_at
    FROM discussion_message
    WHERE discussion_id = d.id AND deleted_at IS NULL
    ORDER BY id DESC LIMIT 1
 ) m ON true
 LEFT JOIN account a ON a.id = m.account_id AND a.deleted_at IS NULL
 WHERE d.id > $1 AND ($2::bigint = 0 OR d.film_id = $2)
 ORDER BY d.id LIMIT $4`

const discussionMessageSelect = `
 SELECT json_build_object(
    'id', m.id::text,
    'text', m.message_text,
    'edited', m.updated_at > m.created_at,
    'userId', m.account_id::text,
    'author', CASE WHEN COALESCE(a.is_private, false) THEN 'Анонимный пользователь' ELSE a.username END,
    'avatar', CASE WHEN COALESCE(a.is_private, false) THEN NULL ELSE
        (SELECT '/static/' || storage_key FROM file WHERE id = a.avatar_file_id) END,
    'quoteId', m.quote_id::text,
    'quote', (
        SELECT json_build_object(
            'author', CASE WHEN COALESCE(qa.is_private, false) THEN 'Анонимный пользователь' ELSE qa.username END,
            'text', qm.message_text)
        FROM discussion_message qm
        LEFT JOIN account qa ON qa.id = qm.account_id AND qa.deleted_at IS NULL
        WHERE qm.id = m.quote_id AND qm.discussion_id = m.discussion_id AND qm.deleted_at IS NULL
    ),
    'created', floor(extract(epoch FROM m.created_at) * 1000),
    'mediaId', CASE WHEN EXISTS (
        SELECT FROM discussion_photo WHERE message_id = m.id
    ) THEN m.id::text END,
    'votes', (
        SELECT json_agg(json_build_object(
            'emoji', r.emoji,
            'userId', r.account_id::text,
            'name', CASE WHEN COALESCE(v.is_private, false) THEN 'Анонимный пользователь' ELSE v.username END,
            'avatar', CASE WHEN COALESCE(v.is_private, false) THEN NULL ELSE
                (SELECT '/static/' || storage_key FROM file WHERE id = v.avatar_file_id) END
        ) ORDER BY r.account_id)
        FROM discussion_reaction r
        JOIN account v ON v.id = r.account_id AND v.deleted_at IS NULL
        WHERE r.message_id = m.id
    )
 )
 FROM discussion_message m
 LEFT JOIN account a ON a.id = m.account_id AND a.deleted_at IS NULL`

const discussionSingleQuery = discussionMessageSelect + `
 WHERE m.id = $1 AND m.discussion_id = $2 AND m.deleted_at IS NULL`

const discussionHistoryQuery = discussionMessageSelect + `
 WHERE m.discussion_id = $1 AND m.deleted_at IS NULL AND ($2::bigint = 0 OR m.id < $2)
 ORDER BY m.id DESC LIMIT $3`

const listDiscussionMessagesQuery = discussionMessageSelect + `
 WHERE m.id > $1 AND m.discussion_id = $2 AND m.deleted_at IS NULL
 ORDER BY m.id LIMIT $3`

const (
	listDiscussionPhotosQuery = `
    SELECT p.content
    FROM discussion_photo p
    JOIN discussion_message m ON m.id = p.message_id
    WHERE m.id = $1 AND m.deleted_at IS NULL
    ORDER BY p.position`

	createDiscussionThreadQuery = `
    INSERT INTO film_discussion (film_id, topic)
    SELECT id, $2 FROM film WHERE id = $1
    RETURNING id`

	lockThreadForWriteQuery = `
    SELECT is_closed FROM film_discussion
    WHERE id = $1
    FOR UPDATE`

	lockQuotedMessageQuery = `
    SELECT id FROM discussion_message
    WHERE id = $1 AND discussion_id = $2 AND deleted_at IS NULL
    FOR SHARE`

	createDiscussionMessageQuery = `
    INSERT INTO discussion_message (discussion_id, account_id, message_text, quote_id)
    VALUES ($1, $2, $3, NULLIF($4::bigint, 0))
    RETURNING id`

	addDiscussionPhotoQuery = `
    INSERT INTO discussion_photo (message_id, position, content)
    VALUES ($1, $2, $3)`

	toggleDiscussionLikeQuery = `
    WITH removed AS (
        DELETE FROM discussion_like
        WHERE discussion_id = $1 AND account_id = $2
        RETURNING 1
    )
    INSERT INTO discussion_like (discussion_id, account_id)
    SELECT $1, $2 WHERE NOT EXISTS (SELECT FROM removed)`

	lockMessageForReactionQuery = `
    SELECT d.is_closed, m.discussion_id
    FROM film_discussion d
    JOIN discussion_message m ON d.id = m.discussion_id
    WHERE m.id = $1 AND m.deleted_at IS NULL
    FOR SHARE OF d FOR UPDATE OF m`

	removeDiscussionReactionQuery = `
    DELETE FROM discussion_reaction
    WHERE message_id = $1 AND account_id = $2 AND emoji = $3
    RETURNING 1`

	countDiscussionReactionsQuery = `
    SELECT count(*) FROM discussion_reaction
    WHERE message_id = $1 AND account_id = $2`

	addDiscussionReactionQuery = `
    INSERT INTO discussion_reaction (message_id, account_id, emoji)
    VALUES ($1, $2, $3)`

	lockMessageForDeletionQuery = `
    SELECT account_id, discussion_id FROM discussion_message
    WHERE id = $1 AND deleted_at IS NULL
    FOR UPDATE`

	softDeleteMessageQuery = `
    UPDATE discussion_message
    SET deleted_at = now(), deleted_by = $2
    WHERE id = $1`

	deleteMessageReactionsQuery = `
    DELETE FROM discussion_reaction WHERE message_id = $1`

	deleteMessagePhotosQuery = `
    DELETE FROM discussion_photo WHERE message_id = $1`

	lockMessageForEditQuery = `
    SELECT m.account_id, d.is_closed,
           EXISTS (SELECT FROM discussion_photo WHERE message_id = m.id), m.discussion_id
    FROM film_discussion d
    JOIN discussion_message m ON d.id = m.discussion_id
    WHERE m.id = $1 AND m.deleted_at IS NULL
    FOR SHARE OF d FOR UPDATE OF m`

	editDiscussionMessageQuery = `
    UPDATE discussion_message
    SET message_text = $2
    WHERE id = $1 AND message_text <> $2`
)
