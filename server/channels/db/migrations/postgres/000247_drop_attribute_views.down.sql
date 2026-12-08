-- Recreate the views as 000246 left them.

DROP MATERIALIZED VIEW IF EXISTS UserAttributeView;
DROP MATERIALIZED VIEW IF EXISTS ChannelAttributeView;

CREATE MATERIALIZED VIEW IF NOT EXISTS UserAttributeView AS
WITH live_options AS (
    SELECT pf.ID AS FieldID, po.ID AS OptionID
    FROM PropertyFields pf
    JOIN PropertyOptions po
      ON po.FieldID IN (pf.ID, COALESCE(NULLIF(pf.LinkedFieldID, ''), pf.ID))
     AND po.DeleteAt = 0
    WHERE pf.Type IN ('select', 'multiselect', 'rank', 'graph')
      AND pf.ObjectType = 'user'
      AND pf.DeleteAt = 0
),
-- A select or rank value is one option identifier; a multiselect or graph
-- value is an array of them.
held_options AS (
    SELECT pv.ID AS ValueID, pv.FieldID, held.OptionID
    FROM PropertyValues pv
    JOIN PropertyFields pf ON pf.ID = pv.FieldID
    CROSS JOIN LATERAL jsonb_array_elements(
        CASE WHEN jsonb_typeof(pv.Value) = 'array' THEN pv.Value ELSE jsonb_build_array(pv.Value) END
    ) AS held(OptionID)
    WHERE pv.DeleteAt = 0
      AND pf.DeleteAt = 0
      AND pf.ObjectType = 'user'
      AND ((pf.Type IN ('select', 'rank') AND jsonb_typeof(pv.Value) = 'string' AND pv.Value #>> '{}' <> '')
        OR (pf.Type IN ('multiselect', 'graph') AND jsonb_typeof(pv.Value) = 'array'))
),
stale_values AS (
    SELECT h.ValueID
    FROM held_options h
    LEFT JOIN live_options l ON l.FieldID = h.FieldID AND l.OptionID = h.OptionID #>> '{}'
    WHERE l.OptionID IS NULL OR jsonb_typeof(h.OptionID) <> 'string'
)
SELECT
    pv.GroupID,
    pv.TargetID,
    pv.TargetType,
    jsonb_object_agg(
        pf.Name,
        CASE
            WHEN pf.Type = 'select' THEN (
                SELECT to_jsonb(po.Name)
                FROM PropertyOptions po
                WHERE po.ID = pv.Value #>> '{}'
                  AND po.FieldID IN (pf.ID, COALESCE(NULLIF(pf.LinkedFieldID, ''), pf.ID))
                  AND po.DeleteAt = 0
                LIMIT 1
            )
            WHEN pf.Type = 'multiselect' AND jsonb_typeof(pv.Value) = 'array' THEN (
                SELECT jsonb_agg(po.Name)
                FROM jsonb_array_elements_text(pv.Value) AS option_id
                JOIN PropertyOptions po
                  ON po.ID = option_id
                 AND po.FieldID IN (pf.ID, COALESCE(NULLIF(pf.LinkedFieldID, ''), pf.ID))
                 AND po.DeleteAt = 0
            )
            WHEN pf.Type = 'rank' THEN (
                SELECT jsonb_build_object(
                    'name', po.Name,
                    'rank', po.Rank
                )
                FROM PropertyOptions po
                WHERE po.ID = pv.Value #>> '{}'
                  AND po.FieldID IN (pf.ID, COALESCE(NULLIF(pf.LinkedFieldID, ''), pf.ID))
                  AND po.DeleteAt = 0
                LIMIT 1
            )
            WHEN pf.Type = 'graph' AND jsonb_typeof(pv.Value) = 'array' THEN COALESCE((
                SELECT jsonb_agg(po.ID)
                FROM jsonb_array_elements_text(pv.Value) AS option_id
                JOIN PropertyOptions po
                  ON po.ID = option_id
                 AND po.FieldID IN (pf.ID, COALESCE(NULLIF(pf.LinkedFieldID, ''), pf.ID))
                 AND po.DeleteAt = 0
            ), '[]'::jsonb)
            WHEN pf.Type = 'graph' THEN '[]'::jsonb
            ELSE pv.Value
        END
    ) AS Attributes
FROM PropertyValues pv
LEFT JOIN PropertyFields pf ON pf.ID = pv.FieldID
WHERE (pv.DeleteAt = 0 OR pv.DeleteAt IS NULL)
  AND (pf.DeleteAt = 0 OR pf.DeleteAt IS NULL)
  AND pf.ObjectType = 'user'
  -- Here rather than in held_options, where it would cost the refresh a third.
  AND (pf.Type NOT IN ('select', 'rank') OR (jsonb_typeof(pv.Value) = 'string' AND pv.Value #>> '{}' <> ''))
  AND NOT EXISTS (SELECT 1 FROM stale_values s WHERE s.ValueID = pv.ID)
GROUP BY pv.GroupID, pv.TargetID, pv.TargetType;

CREATE MATERIALIZED VIEW IF NOT EXISTS ChannelAttributeView AS
WITH live_options AS (
    SELECT pf.ID AS FieldID, po.ID AS OptionID
    FROM PropertyFields pf
    JOIN PropertyOptions po
      ON po.FieldID IN (pf.ID, COALESCE(NULLIF(pf.LinkedFieldID, ''), pf.ID))
     AND po.DeleteAt = 0
    WHERE pf.Type IN ('select', 'multiselect', 'rank', 'graph')
      AND pf.ObjectType = 'channel'
      AND pf.DeleteAt = 0
),
-- A select or rank value is one option identifier; a multiselect or graph
-- value is an array of them.
held_options AS (
    SELECT pv.ID AS ValueID, pv.FieldID, held.OptionID
    FROM PropertyValues pv
    JOIN PropertyFields pf ON pf.ID = pv.FieldID
    CROSS JOIN LATERAL jsonb_array_elements(
        CASE WHEN jsonb_typeof(pv.Value) = 'array' THEN pv.Value ELSE jsonb_build_array(pv.Value) END
    ) AS held(OptionID)
    WHERE pv.DeleteAt = 0
      AND pf.DeleteAt = 0
      AND pf.ObjectType = 'channel'
      AND ((pf.Type IN ('select', 'rank') AND jsonb_typeof(pv.Value) = 'string' AND pv.Value #>> '{}' <> '')
        OR (pf.Type IN ('multiselect', 'graph') AND jsonb_typeof(pv.Value) = 'array'))
),
stale_values AS (
    SELECT h.ValueID
    FROM held_options h
    LEFT JOIN live_options l ON l.FieldID = h.FieldID AND l.OptionID = h.OptionID #>> '{}'
    WHERE l.OptionID IS NULL OR jsonb_typeof(h.OptionID) <> 'string'
)
SELECT
    pv.GroupID,
    pv.TargetID,
    pv.TargetType,
    jsonb_object_agg(
        pf.Name,
        CASE
            WHEN pf.Type = 'select' THEN (
                SELECT to_jsonb(po.Name)
                FROM PropertyOptions po
                WHERE po.ID = pv.Value #>> '{}'
                  AND po.FieldID IN (pf.ID, COALESCE(NULLIF(pf.LinkedFieldID, ''), pf.ID))
                  AND po.DeleteAt = 0
                LIMIT 1
            )
            WHEN pf.Type = 'multiselect' AND jsonb_typeof(pv.Value) = 'array' THEN (
                SELECT jsonb_agg(po.Name)
                FROM jsonb_array_elements_text(pv.Value) AS option_id
                JOIN PropertyOptions po
                  ON po.ID = option_id
                 AND po.FieldID IN (pf.ID, COALESCE(NULLIF(pf.LinkedFieldID, ''), pf.ID))
                 AND po.DeleteAt = 0
            )
            WHEN pf.Type = 'rank' THEN (
                SELECT jsonb_build_object(
                    'name', po.Name,
                    'rank', po.Rank
                )
                FROM PropertyOptions po
                WHERE po.ID = pv.Value #>> '{}'
                  AND po.FieldID IN (pf.ID, COALESCE(NULLIF(pf.LinkedFieldID, ''), pf.ID))
                  AND po.DeleteAt = 0
                LIMIT 1
            )
            WHEN pf.Type = 'graph' AND jsonb_typeof(pv.Value) = 'array' THEN COALESCE((
                SELECT jsonb_agg(po.ID)
                FROM jsonb_array_elements_text(pv.Value) AS option_id
                JOIN PropertyOptions po
                  ON po.ID = option_id
                 AND po.FieldID IN (pf.ID, COALESCE(NULLIF(pf.LinkedFieldID, ''), pf.ID))
                 AND po.DeleteAt = 0
            ), '[]'::jsonb)
            WHEN pf.Type = 'graph' THEN '[]'::jsonb
            ELSE pv.Value
        END
    ) AS Attributes
FROM PropertyValues pv
LEFT JOIN PropertyFields pf ON pf.ID = pv.FieldID
WHERE (pv.DeleteAt = 0 OR pv.DeleteAt IS NULL)
  AND (pf.DeleteAt = 0 OR pf.DeleteAt IS NULL)
  AND pf.ObjectType = 'channel'
  -- Here rather than in held_options, where it would cost the refresh a third.
  AND (pf.Type NOT IN ('select', 'rank') OR (jsonb_typeof(pv.Value) = 'string' AND pv.Value #>> '{}' <> ''))
  AND NOT EXISTS (SELECT 1 FROM stale_values s WHERE s.ValueID = pv.ID)
GROUP BY pv.GroupID, pv.TargetID, pv.TargetType;
