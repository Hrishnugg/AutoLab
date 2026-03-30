ALTER TABLE research_items DROP CONSTRAINT IF EXISTS research_items_source_check;

ALTER TABLE research_items
  ADD CONSTRAINT research_items_source_check
  CHECK (source IN (
    'arxiv',
    'github',
    'huggingface',
    'semantic_scholar',
    'openalex',
    'websearch',
    'paperswithcode',
    'releasefeeds',
    'socialnews'
  ));

ALTER TABLE research_item_observations DROP CONSTRAINT IF EXISTS research_item_observations_source_check;

ALTER TABLE research_item_observations
  ADD CONSTRAINT research_item_observations_source_check
  CHECK (source IN (
    'arxiv',
    'github',
    'huggingface',
    'semantic_scholar',
    'openalex',
    'websearch',
    'paperswithcode',
    'releasefeeds',
    'socialnews'
  ));
