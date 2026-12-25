BEGIN;
CREATE OR REPLACE VIEW presentation_queue AS
WITH RECURSIVE chain AS (
    SELECT p.id AS root, p.id, p.repost_from, p.updated_at,
           coalesce(-p.author_community_id,p.author_profile_id) AS author, 0 AS depth
    FROM presentation s JOIN post p ON true
    WHERE p.deleted_at IS NULL AND (p.suggested_community_id IS NULL OR p.suggestion_status='approved')
    UNION ALL
    SELECT c.root, p.id, p.repost_from, p.updated_at,
           coalesce(-p.author_community_id,p.author_profile_id), c.depth+1
    FROM chain c JOIN post p ON p.id=c.repost_from
    WHERE p.deleted_at IS NULL AND (p.suggested_community_id IS NULL OR p.suggestion_status='approved')
      AND c.depth < 64
), versions AS (
    SELECT root, array_agg(author ORDER BY depth) authors,
           md5(string_agg(concat_ws('/',id,extract(epoch FROM updated_at),
              (SELECT string_agg(pm.media_id::text,',' ORDER BY pm.created_at,pm.media_id)
               FROM post_media pm JOIN media m ON m.id=pm.media_id
               WHERE pm.post_id=c.id AND pm.deleted_at IS NULL AND m.deleted_at IS NULL)
           ),';' ORDER BY depth)) AS version
    FROM chain c
    GROUP BY root HAVING bool_or(repost_from IS NULL)
)
SELECT v.root, p.uid, v.version, v.authors, d.ticket,
       CASE WHEN d.version IS DISTINCT FROM v.version THEN 'pending'
            WHEN d.approved THEN 'approved' ELSE 'rejected' END AS status
FROM versions v JOIN post p ON p.id=v.root
LEFT JOIN presentation_decision d ON d.post_id=v.root
WHERE NOT EXISTS (SELECT FROM presentation_block b WHERE b.author=ANY(v.authors));


-- Capture the exact versions present when the moderator starts the session.
INSERT INTO presentation_decision(session_uid, post_id, version, approved)
SELECT s.uid, q.root, q.version, true FROM presentation_queue q
JOIN post p ON p.id=q.root CROSS JOIN presentation s
WHERE p.id <= s.after_id AND p.created_at <= s.started_at
ORDER BY q.root ON CONFLICT (post_id) DO NOTHING;
COMMIT;
