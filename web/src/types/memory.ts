export interface MemorySearchHit {
  research_item_id: string;
  source_document_id: string;
  research_title: string;
  content_type: string;
  chunk_index: number;
  content: string;
  score: number;
}

export interface ReportSearchHit {
  report_id: string;
  thread_id: string;
  title: string;
  summary: string;
  storage_uri: string;
  match_strength: number;
}

export interface SearchResult {
  query: string;
  chunks: MemorySearchHit[];
  reports: ReportSearchHit[];
}
