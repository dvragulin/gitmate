-- Membership in the normal catalog and in Starred changes independently.
ALTER TABLE projects ADD COLUMN starred INTEGER NOT NULL DEFAULT 0;
ALTER TABLE projects ADD COLUMN star_only INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sync_state ADD COLUMN last_starred INTEGER NOT NULL DEFAULT 0;
CREATE INDEX projects_starred ON projects(instance) WHERE starred=1;
