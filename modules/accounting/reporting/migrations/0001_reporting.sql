-- +goose Up
-- reporting module reads GL data; it does not own tables. The migration creates
-- an empty placeholder so the module has a version table. Real queries go
-- through the gl engine's interface, never direct SQL on gl.* tables.
CREATE SCHEMA IF NOT EXISTS reporting;

-- +goose Down
-- reporting owns no data; nothing to drop.