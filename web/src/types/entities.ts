export interface ThreadListItem {
  id: string;
  slug: string;
  title: string;
  status: string;
  current_manifest_id?: string | null;
  priority: number;
  allocation: {
    portfolio_tier: string;
    queue_priority: number;
    dispatch_policy: string;
    target_budget_cents: number;
    max_parallel_experiments: number;
  };
  updated_at: string;
}

export interface ProposalListItem {
  id: string;
  thread_id: string;
  source_research_item_id: string;
  title: string;
  status: string;
  approved_by: string;
  current_manifest_id?: string | null;
  review_count: number;
  created_at: string;
  updated_at: string;
}

export interface ReportListItem {
  id: string;
  thread_id: string;
  proposal_id?: string | null;
  experiment_id?: string | null;
  title: string;
  summary: string;
  status: string;
  created_at: string;
}
