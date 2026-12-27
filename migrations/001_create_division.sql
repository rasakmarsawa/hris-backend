-- Migration: create division table (append-only / immutable effective-dated)
CREATE TABLE IF NOT EXISTS division (
    division_id        BIGSERIAL    PRIMARY KEY,
    division_cd        VARCHAR(5)   NOT NULL,
    valid_from         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    is_active          BOOLEAN      NOT NULL DEFAULT TRUE,
    division_name      VARCHAR(100) NOT NULL,
    parent_division_id BIGINT       NULL REFERENCES division(division_id),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         VARCHAR(50)  NOT NULL,

    CONSTRAINT chk_division_not_self_parent CHECK (
        parent_division_id IS NULL OR parent_division_id <> division_id
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_division_cd_valid_from
    ON division (division_cd, valid_from DESC);

CREATE INDEX IF NOT EXISTS idx_division_parent_id ON division (parent_division_id);
