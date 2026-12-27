-- Migration: create view for current active divisions
CREATE OR REPLACE VIEW v_division_current AS
SELECT
    latest.division_id,
    latest.division_cd,
    latest.valid_from,
    latest.is_active,
    latest.division_name,
    latest.parent_division_id,
    latest.created_at,
    latest.created_by
FROM (
    SELECT DISTINCT ON (division_cd)
        division_id,
        division_cd,
        valid_from,
        is_active,
        division_name,
        parent_division_id,
        created_at,
        created_by
    FROM division
    WHERE valid_from <= NOW()
    ORDER BY division_cd, valid_from DESC
) latest
WHERE latest.is_active = TRUE;
