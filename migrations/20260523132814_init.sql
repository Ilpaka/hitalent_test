-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS departments (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT NOT NULL CHECK (CHAR_LENGTH(name) BETWEEN 1 AND 200),
    parent_id  BIGINT REFERENCES departments(id)
        ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT chk_self_reference CHECK (parent_id IS NULL OR parent_id <> id)
);

-- индекс на (parent_id, name) для непустых parent_id
CREATE UNIQUE INDEX IF NOT EXISTS idx_departments_parent_name
    ON departments(parent_id, name)
    WHERE parent_id IS NOT NULL;

-- индекс на (name) только для root-уровня (parent_id IS NULL)
CREATE UNIQUE INDEX IF NOT EXISTS idx_departments_root_name
    ON departments(name)
    WHERE parent_id IS NULL;

-- обычный индекс по parent_id для рекурсивных запросов
CREATE INDEX IF NOT EXISTS idx_departments_parent_id
    ON departments(parent_id);


CREATE TABLE IF NOT EXISTS employees (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    department_id   BIGINT NOT NULL REFERENCES departments(id) ON DELETE CASCADE,
    full_name       TEXT NOT NULL CHECK (CHAR_LENGTH(full_name) BETWEEN 1 AND 200),
    position        TEXT NOT NULL CHECK (CHAR_LENGTH(position) BETWEEN 1 AND 200),
    hired_at        DATE,
    created_at      TIMESTAMPTZ NOT NULL
);

-- индекс под "GET /departments/{id} with include_employees"
CREATE INDEX IF NOT EXISTS idx_employees_department_created
    ON employees(department_id, created_at);


-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS employees;
DROP TABLE IF EXISTS departments;
-- +goose StatementEnd