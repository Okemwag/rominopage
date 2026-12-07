-- +goose Up
CREATE TABLE schema_contracts (
    name text PRIMARY KEY,
    version integer NOT NULL CHECK (version > 0),
    updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO schema_contracts (name, version) VALUES ('core', 1);

-- +goose Down
DROP TABLE schema_contracts;
