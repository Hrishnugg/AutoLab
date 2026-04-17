export const ARTIFACT_KIND_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: 'All Kinds' },
  { value: 'report_md', label: 'report_md' },
  { value: 'metrics_json', label: 'metrics_json' },
  { value: 'source_pdf', label: 'source_pdf' },
  { value: 'checkpoint', label: 'checkpoint' },
  { value: 'stdout_log', label: 'stdout_log' },
  { value: 'stderr_log', label: 'stderr_log' },
  { value: 'run_summary', label: 'run_summary' },
  { value: 'manifest', label: 'manifest' },
];

export const OWNER_KIND_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: 'All Owners' },
  { value: 'experiment_run', label: 'experiment_run' },
  { value: 'report', label: 'report' },
  { value: 'research_item', label: 'research_item' },
  { value: 'manifest', label: 'manifest' },
];

const KIND_COLORS: Record<string, string> = {
  report_md: 'bg-forest/10 text-forest',
  metrics_json: 'bg-amber/15 text-amber',
  source_pdf: 'bg-forest/10 text-text-secondary',
  checkpoint: 'bg-amber/10 text-amber',
  stdout_log: 'bg-white/50 text-text-secondary',
  stderr_log: 'bg-coral/15 text-coral',
  run_summary: 'bg-amber/15 text-amber',
  manifest: 'bg-forest/8 text-text-primary',
};

export function getKindPillClass(kind: string): string {
  return KIND_COLORS[kind] ?? 'bg-white/40 text-text-primary';
}

export function formatBytes(bytes: number): string {
  if (bytes === 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.floor(Math.log(bytes) / Math.log(1024));
  const value = bytes / Math.pow(1024, i);
  return `${value < 10 ? value.toFixed(1) : Math.round(value)} ${units[i]}`;
}

export function getArtifactReference(metadata: Record<string, unknown> | undefined, ownerKind: string, ownerId: string): string {
  if (metadata) {
    if (typeof metadata.name === 'string') return metadata.name;
    if (typeof metadata.title === 'string') return metadata.title;
    if (typeof metadata.label === 'string') return metadata.label;
    if (typeof metadata.description === 'string') return metadata.description;
    if (ownerKind === 'manifest') {
      const scope = typeof metadata.scope === 'string' ? metadata.scope : null;
      if (scope === 'proposal') return 'proposal manifest';
      if (scope === 'thread') return 'thread manifest';
      if (scope === 'global') return 'global manifest';
      return 'manifest bundle';
    }
  }
  return `${ownerKind} / ${ownerId.slice(0, 8)}`;
}
