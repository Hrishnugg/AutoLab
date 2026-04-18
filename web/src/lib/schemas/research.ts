import { z } from 'zod';

export const ResearchItemSchema = z.object({
  id: z.string(),
  kind: z.string(),
  source: z.string(),
  title: z.string(),
  status: z.string(),
  domain: z.string(),
  scout_key: z.string(),
  scout_recommendation: z.string(),
  scout_relevance: z.number(),
  scout_novelty: z.number(),
  scout_urgency: z.number(),
  scout_confidence: z.number(),
  taste_version: z.string(),
  taste_score: z.number(),
  taste_confidence: z.number(),
  has_pdf_artifact: z.boolean(),
  has_full_text: z.boolean(),
  published_at: z.string().nullable(),
  created_at: z.string(),
});

export type ResearchItem = z.infer<typeof ResearchItemSchema>;

export interface ListResearchItemsParams {
  limit?: number;
  status?: string;
  kind?: string;
  domain?: string;
  source?: string;
}
