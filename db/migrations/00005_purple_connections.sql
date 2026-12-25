-- +goose Up
-- Green is kept for "connected", so connections marked green become purple.
UPDATE db_connection SET color = 'purple' WHERE color = 'green';
UPDATE preset_change SET color = 'purple' WHERE color = 'green';

-- +goose Down
UPDATE db_connection SET color = 'green' WHERE color = 'purple';
UPDATE preset_change SET color = 'green' WHERE color = 'purple';
