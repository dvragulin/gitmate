CREATE TABLE instances (name TEXT PRIMARY KEY, url TEXT NOT NULL);
CREATE TABLE sync_state (
  instance TEXT PRIMARY KEY REFERENCES instances(name), status TEXT NOT NULL,
  last_attempt INTEGER NOT NULL DEFAULT 0, last_success INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT ''
);
CREATE TABLE groups (
  instance TEXT NOT NULL REFERENCES instances(name), group_id INTEGER NOT NULL, full_path TEXT NOT NULL,
  data TEXT NOT NULL, PRIMARY KEY (instance, group_id)
);
CREATE INDEX groups_path ON groups(instance, full_path COLLATE NOCASE);
CREATE TABLE projects (
  instance TEXT NOT NULL REFERENCES instances(name), project_id INTEGER NOT NULL, name TEXT NOT NULL,
  namespace_path TEXT NOT NULL, archived INTEGER NOT NULL, available INTEGER NOT NULL,
  data TEXT NOT NULL, PRIMARY KEY (instance, project_id)
);
CREATE INDEX projects_path ON projects(namespace_path COLLATE NOCASE);
CREATE INDEX projects_name ON projects(name COLLATE NOCASE);
CREATE INDEX projects_availability ON projects(instance, available, archived);
CREATE TABLE repositories (
  instance TEXT NOT NULL, project_id INTEGER NOT NULL, present INTEGER NOT NULL, next_fetch INTEGER NOT NULL,
  data TEXT NOT NULL, PRIMARY KEY (instance, project_id)
);
CREATE INDEX repositories_schedule ON repositories(present, next_fetch);
CREATE TABLE operations (
  id INTEGER PRIMARY KEY, instance TEXT NOT NULL, project_id INTEGER NOT NULL, kind TEXT NOT NULL,
  status TEXT NOT NULL, created INTEGER NOT NULL, started INTEGER NOT NULL DEFAULT 0,
  finished INTEGER NOT NULL DEFAULT 0, attempts INTEGER NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT '',
  progress TEXT NOT NULL DEFAULT ''
);
CREATE INDEX operations_project ON operations(instance, project_id, id DESC);
CREATE INDEX operations_status ON operations(status, id DESC);
