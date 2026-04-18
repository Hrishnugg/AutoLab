import { z } from 'zod';

export const MemorySearchHitSchema = z.object({
  research_item_id: z.string(),
  source_document_id: z.string(),
  research_title: z.string(),
  content_type: z.string(),
  chunk_index: z.number(),
  content: z.string(),
  score: z.number(),
});

export const ReportSearchHitSchema = z.object({
  report_id: z.string(),
  thread_id: z.string(),
  title: z.string(),
  summary: z.string(),
  storage_uri: z.string(),
  match_strength: z.number(),
});

export const SearchResultSchema = z.object({
  query: z.string(),
  chunks: z.array(MemorySearchHitSchema),
  reports: z.array(ReportSearchHitSchema),
});

export type MemorySearchHit = z.infer<typeof MemorySearchHitSchema>;
export type ReportSearchHit = z.infer<typeof ReportSearchHitSchema>;
export type SearchResult = z.infer<typeof SearchResultSchema>;
