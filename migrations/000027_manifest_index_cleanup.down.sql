CREATE UNIQUE INDEX idx_manifests_scope_thread_version_unique
  ON manifests (
    scope,
    COALESCE(thread_id, '00000000-0000-0000-0000-000000000000'::uuid),
    version
  );
