export interface ProposalDetail {
  proposal: {
    id: string;
    thread_id: string;
    source_research_item_id?: string | null;
    title: string;
    summary: string;
    hypothesis: string;
    status: string;
    revision_number: number;
    revision_reason: string;
    execution_plan?: Record<string, unknown>;
    evaluation_plan?: Record<string, unknown>;
    compute_estimate?: Record<string, unknown>;
    risk_assessment?: Record<string, unknown>;
    created_at: string;
    updated_at: string;
  };
  current_manifest_id?: string | null;
  experiments: { id: string; name: string; status: string }[];
  latest_report?: { id: string; title: string; summary: string } | null;
}

export interface ProposalReview {
  id: string;
  proposal_id: string;
  reviewer_role: string;
  model_provider: string;
  model_name: string;
  primary_axis: string;
  recommendation: string;
  created_at: string;
}

export interface CouncilEscalation {
  id: string;
  proposal_id: string;
  route: string;
  status: string;
  reasons?: string[];
  summary: string;
  current_round: number;
  final_recommendation: string;
  resolved_by: string;
  created_at: string;
  updated_at: string;
}
