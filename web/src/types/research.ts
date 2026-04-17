export interface ResearchItem {
  id: string;
  kind: string;
  source: string;
  title: string;
  status: string;
  domain: string;
  scout_key: string;
  scout_recommendation: string;
  scout_relevance: number;
  scout_novelty: number;
  scout_urgency: number;
  scout_confidence: number;
  taste_version: string;
  taste_score: number;
  taste_confidence: number;
  has_pdf_artifact: boolean;
  has_full_text: boolean;
  published_at: string | null;
  created_at: string;
}

export interface ListResearchItemsParams {
  limit?: number;
  status?: string;
  kind?: string;
  domain?: string;
  source?: string;
}
