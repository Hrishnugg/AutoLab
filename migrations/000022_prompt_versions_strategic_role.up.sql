ALTER TABLE prompt_versions DROP CONSTRAINT IF EXISTS prompt_versions_role_check;

ALTER TABLE prompt_versions
  ADD CONSTRAINT prompt_versions_role_check
  CHECK (role IN ('scout', 'architect', 'reviewer', 'council', 'strategic_council', 'chronicler', 'manifest'));
