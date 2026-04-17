export const SOURCE_OPTIONS = [
  { value: '', label: 'All' },
  { value: 'arxiv', label: 'arXiv' },
  { value: 'github', label: 'GitHub' },
  { value: 'huggingface', label: 'HF' },
  { value: 'openalex', label: 'OA' },
  { value: 'semantic_scholar', label: 'SS' },
];

export const REC_OPTIONS = [
  { value: '', label: 'All' },
  { value: 'propose', label: 'propose' },
  { value: 'hydrate', label: 'hydrate' },
  { value: 'watch', label: 'watch' },
  { value: 'archive', label: 'archive' },
];

const SOURCE_PILL_COLORS: Record<string, string> = {
  arxiv: 'bg-forest/15 text-forest',
  github: 'bg-text-primary/10 text-text-primary',
  huggingface: 'bg-amber/15 text-amber',
  openalex: 'bg-coral/10 text-coral',
  semantic_scholar: 'bg-forest/10 text-forest',
};

export function getSourcePillClass(source: string): string {
  return SOURCE_PILL_COLORS[source] ?? 'bg-white/40 text-text-secondary';
}

const REC_PILL_COLORS: Record<string, string> = {
  propose: 'bg-forest/15 text-forest',
  hydrate: 'bg-amber/15 text-amber',
  watch: 'bg-white/40 text-text-secondary',
  archive: 'bg-text-muted/15 text-text-muted',
};

export function getRecPillClass(rec: string): string {
  return REC_PILL_COLORS[rec] ?? 'bg-white/40 text-text-secondary';
}

export function formatSourceLabel(source: string): string {
  const map: Record<string, string> = {
    arxiv: 'arXiv',
    github: 'GitHub',
    huggingface: 'HF',
    openalex: 'OpenAlex',
    semantic_scholar: 'SemScholar',
  };
  return map[source] ?? source;
}
