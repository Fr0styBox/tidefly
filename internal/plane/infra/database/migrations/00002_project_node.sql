-- +goose Up
-- NULL: not placed yet, '': the plane, otherwise a worker.
ALTER TABLE projects ADD COLUMN worker_id varchar(64);
ALTER TABLE services ADD COLUMN placed boolean NOT NULL DEFAULT false;

-- What was deployed stays where it is.
UPDATE services SET placed = true WHERE manifest_json <> '';
-- A project with services on the plane belongs to the plane, else to the worker
-- that has most of them.
UPDATE projects SET worker_id = (
    SELECT coalesce(s.worker_id, '') FROM services s
    WHERE s.project_id = projects.id AND s.placed
    GROUP BY coalesce(s.worker_id, '')
    ORDER BY coalesce(s.worker_id, '') = '' DESC, count(*) DESC
    LIMIT 1
);
