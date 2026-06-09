package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type ManifestSourceRef struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Title  string `json:"title,omitempty"`
	Status string `json:"status,omitempty"`
}

type ManifestRetrievalSeed struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Query string `json:"query"`
}

type ManifestBuildLimits struct {
	Reports     int
	Discoveries int
	Threads     int
	Proposals   int
	Reviews     int
	Votes       int
}

type ManifestDeterministicBundle struct {
	Scope          string                  `json:"scope"`
	ScopeRef       map[string]string       `json:"scope_ref"`
	LinkedEntities map[string]any          `json:"linked_entities"`
	StatusSnapshot map[string]any          `json:"status_snapshot"`
	SourceRefs     []ManifestSourceRef     `json:"source_refs"`
	RetrievalSeeds []ManifestRetrievalSeed `json:"retrieval_seeds"`
	Records        map[string]any          `json:"records"`
}

type ProposalManifestCore struct {
	ID                   string          `json:"id"`
	ThreadID             string          `json:"thread_id"`
	SourceResearchItemID *string         `json:"source_research_item_id,omitempty"`
	Title                string          `json:"title"`
	Summary              string          `json:"summary"`
	Hypothesis           string          `json:"hypothesis"`
	Status               string          `json:"status"`
	ApprovedBy           *string         `json:"approved_by,omitempty"`
	ExecutionPlanJSON    json.RawMessage `json:"execution_plan"`
	EvaluationPlanJSON   json.RawMessage `json:"evaluation_plan"`
	ComputeEstimateJSON  json.RawMessage `json:"compute_estimate"`
	RiskAssessmentJSON   json.RawMessage `json:"risk_assessment"`
	SuccessCriteriaJSON  json.RawMessage `json:"success_criteria_json"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

type ManifestThreadCore struct {
	ID                string          `json:"id"`
	Slug              string          `json:"slug"`
	Title             string          `json:"title"`
	Goal              string          `json:"goal"`
	Status            string          `json:"status"`
	Priority          int             `json:"priority"`
	Domain            string          `json:"domain"`
	CurrentManifestID *string         `json:"current_manifest_id,omitempty"`
	MetadataJSON      json.RawMessage `json:"metadata"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type ManifestResearchItemCore struct {
	ID              string          `json:"id"`
	Kind            string          `json:"kind"`
	Source          string          `json:"source"`
	Title           string          `json:"title"`
	Summary         string          `json:"summary"`
	CanonicalURL    string          `json:"canonical_url"`
	Status          string          `json:"status"`
	Domain          string          `json:"domain"`
	PublishedAt     *time.Time      `json:"published_at,omitempty"`
	TagsJSON        json.RawMessage `json:"tags"`
	MetadataJSON    json.RawMessage `json:"metadata"`
	HasPDFArtifact  bool            `json:"has_pdf_artifact"`
	HasFullText     bool            `json:"has_full_text"`
	FullTextSnippet string          `json:"full_text_snippet"`
}

type ManifestProposalListItem struct {
	ID                string    `json:"id"`
	Title             string    `json:"title"`
	Status            string    `json:"status"`
	CurrentManifestID *string   `json:"current_manifest_id,omitempty"`
	UpdatedAt         time.Time `json:"updated_at"`
	ApprovedBy        *string   `json:"approved_by,omitempty"`
}

type ManifestTasteScore struct {
	VersionName string          `json:"version_name"`
	FinalScore  float64         `json:"final_score"`
	Confidence  float64         `json:"confidence"`
	SignalsJSON json.RawMessage `json:"signals"`
}

type ManifestExperimentSummary struct {
	Experiment Experiment            `json:"experiment"`
	Runs       []ExperimentRunDetail `json:"runs"`
}

type ManifestTargets struct {
	ThreadIDs   []string
	ProposalIDs []string
}

type ListManifestsParams struct {
	Limit      int
	Cursor     string
	Scope      string
	ThreadID   string
	ProposalID string
	LatestOnly bool
}

type ManifestListItem struct {
	ID             string          `json:"id"`
	Scope          string          `json:"scope"`
	ThreadID       *string         `json:"thread_id,omitempty"`
	ProposalID     *string         `json:"proposal_id,omitempty"`
	Version        int             `json:"version"`
	Status         string          `json:"status"`
	Summary        string          `json:"summary"`
	CreatedAt      time.Time       `json:"created_at"`
	ThreadTitle    *string         `json:"thread_title,omitempty"`
	ThreadSlug     *string         `json:"thread_slug,omitempty"`
	ProposalTitle  *string         `json:"proposal_title,omitempty"`
	SourceRefCount int             `json:"source_ref_count"`
	StatusSnapshot json.RawMessage `json:"status_snapshot"`
}

func (s *Store) GetManifest(ctx context.Context, manifestID string) (Manifest, bool, error) {
	if s.db == nil {
		return Manifest{}, false, fmt.Errorf("database not configured")
	}

	var manifest Manifest
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			scope,
			CASE WHEN thread_id IS NULL THEN NULL ELSE thread_id::text END,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			version,
			status,
			summary,
			storage_uri,
			payload,
			created_at
		FROM manifests
		WHERE id = $1::uuid
	`, manifestID).Scan(
		&manifest.ID,
		&manifest.Scope,
		&manifest.ThreadID,
		&manifest.ProposalID,
		&manifest.Version,
		&manifest.Status,
		&manifest.Summary,
		&manifest.StorageURI,
		&manifest.PayloadJSON,
		&manifest.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Manifest{}, false, nil
		}
		return Manifest{}, false, fmt.Errorf("get manifest: %w", err)
	}

	return manifest, true, nil
}

func (s *Store) GetLatestManifest(ctx context.Context, scope string, threadID, proposalID *string) (Manifest, bool, error) {
	if s.db == nil {
		return Manifest{}, false, fmt.Errorf("database not configured")
	}

	var manifest Manifest
	query := `
		SELECT
			id::text,
			scope,
			CASE WHEN thread_id IS NULL THEN NULL ELSE thread_id::text END,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			version,
			status,
			summary,
			storage_uri,
			payload,
			created_at
		FROM manifests
		WHERE status = 'published'
	`
	args := make([]any, 0, 2)
	switch scope {
	case "global":
		query += `
		  AND scope = 'global'
		  AND thread_id IS NULL
		  AND proposal_id IS NULL
		`
	case "thread":
		query += `
		  AND scope = 'thread'
		  AND thread_id = $1::uuid
		  AND proposal_id IS NULL
		`
		args = append(args, nullableStringPtr(threadID))
	case "proposal":
		query += `
		  AND scope = 'proposal'
		  AND proposal_id = $1::uuid
		`
		args = append(args, nullableStringPtr(proposalID))
	default:
		return Manifest{}, false, fmt.Errorf("unsupported manifest scope %q", scope)
	}
	query += `
		ORDER BY version DESC, created_at DESC
		LIMIT 1
	`

	err := s.db.QueryRow(ctx, query, args...).Scan(
		&manifest.ID,
		&manifest.Scope,
		&manifest.ThreadID,
		&manifest.ProposalID,
		&manifest.Version,
		&manifest.Status,
		&manifest.Summary,
		&manifest.StorageURI,
		&manifest.PayloadJSON,
		&manifest.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Manifest{}, false, nil
		}
		return Manifest{}, false, fmt.Errorf("get latest manifest: %w", err)
	}

	return manifest, true, nil
}

func (s *Store) ListManifests(ctx context.Context, params ListManifestsParams) ([]ManifestListItem, string, error) {
	if s.db == nil {
		return nil, "", fmt.Errorf("database not configured")
	}

	limit := normalizeOperatorLimit(params.Limit)
	clauses := []string{"1=1"}
	args := make([]any, 0)

	if scope := strings.TrimSpace(params.Scope); scope != "" {
		switch scope {
		case "global", "thread", "proposal":
			args = append(args, scope)
			clauses = append(clauses, fmt.Sprintf("manifest_list.scope = $%d", len(args)))
		default:
			return nil, "", fmt.Errorf("unsupported manifest scope %q", scope)
		}
	}
	if threadID := strings.TrimSpace(params.ThreadID); threadID != "" {
		args = append(args, threadID)
		clauses = append(clauses, fmt.Sprintf("manifest_list.thread_id = $%d", len(args)))
	}
	if proposalID := strings.TrimSpace(params.ProposalID); proposalID != "" {
		args = append(args, proposalID)
		clauses = append(clauses, fmt.Sprintf("manifest_list.proposal_id = $%d", len(args)))
	}
	if params.LatestOnly {
		clauses = append(clauses, "manifest_list.row_rank = 1")
	}
	if cursorClause, err := appendCreatedCursorClause(params.Cursor, "manifest_list.created_at", "manifest_list.id", &args); err != nil {
		return nil, "", fmt.Errorf("decode manifest cursor: %w", err)
	} else if cursorClause != "" {
		clauses = append(clauses, cursorClause)
	}

	query := fmt.Sprintf(`
		WITH manifest_list AS (
			SELECT
				m.id::text AS id,
				m.scope,
				CASE WHEN m.thread_id IS NULL THEN NULL ELSE m.thread_id::text END AS thread_id,
				CASE WHEN m.proposal_id IS NULL THEN NULL ELSE m.proposal_id::text END AS proposal_id,
				m.version,
				m.status,
				m.summary,
				m.created_at,
				CASE WHEN t.id IS NULL THEN NULL ELSE t.title END AS thread_title,
				CASE WHEN t.id IS NULL THEN NULL ELSE t.slug END AS thread_slug,
				CASE WHEN p.id IS NULL THEN NULL ELSE p.title END AS proposal_title,
				COALESCE(m.payload->'status_snapshot', '{}'::jsonb) AS status_snapshot,
				CASE
					WHEN jsonb_typeof(m.payload->'source_refs') = 'array' THEN jsonb_array_length(m.payload->'source_refs')
					ELSE 0
				END AS source_ref_count,
				ROW_NUMBER() OVER (
					PARTITION BY
						m.scope,
						COALESCE(m.thread_id::text, ''),
						COALESCE(m.proposal_id::text, '')
					ORDER BY m.version DESC, m.created_at DESC, m.id DESC
				) AS row_rank
			FROM manifests m
			LEFT JOIN research_threads t ON t.id = m.thread_id
			LEFT JOIN proposals p ON p.id = m.proposal_id
			WHERE m.status = 'published'
		)
		SELECT
			id,
			scope,
			thread_id,
			proposal_id,
			version,
			status,
			summary,
			created_at,
			thread_title,
			thread_slug,
			proposal_title,
			source_ref_count,
			status_snapshot
		FROM manifest_list
		WHERE %s
		ORDER BY created_at DESC, id DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)+1)
	args = append(args, limit+1)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list manifests: %w", err)
	}
	defer rows.Close()

	items := make([]ManifestListItem, 0, limit+1)
	for rows.Next() {
		var item ManifestListItem
		if err := rows.Scan(
			&item.ID,
			&item.Scope,
			&item.ThreadID,
			&item.ProposalID,
			&item.Version,
			&item.Status,
			&item.Summary,
			&item.CreatedAt,
			&item.ThreadTitle,
			&item.ThreadSlug,
			&item.ProposalTitle,
			&item.SourceRefCount,
			&item.StatusSnapshot,
		); err != nil {
			return nil, "", fmt.Errorf("scan manifest list item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("iterate manifests: %w", err)
	}

	if len(items) <= limit {
		return items, "", nil
	}
	nextCursor := encodeCreatedCursor(items[limit].CreatedAt, items[limit].ID)
	return items[:limit], nextCursor, nil
}

func (s *Store) BuildGlobalManifestBundle(ctx context.Context, limits ManifestBuildLimits) (ManifestDeterministicBundle, error) {
	reports, err := s.ListPublishedReports(ctx, boundedLimit(limits.Reports, 10))
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	discoveries, err := s.ListDiscoveryEntries(ctx, ListDiscoveryEntriesParams{Limit: boundedLimit(limits.Discoveries, 20)})
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	threads, err := s.ListActiveThreads(ctx, boundedLimit(limits.Threads, 10))
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}

	sourceRefs := make([]ManifestSourceRef, 0, len(reports)+len(discoveries)+len(threads))
	retrievalSeeds := make([]ManifestRetrievalSeed, 0, len(reports)+len(discoveries)+len(threads))
	for _, report := range reports {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "report", ID: report.ID, Title: report.Title, Status: report.Status})
		retrievalSeeds = append(retrievalSeeds, ManifestRetrievalSeed{Kind: "report", ID: report.ID, Query: report.Title})
	}
	for _, entry := range discoveries {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "discovery_entry", ID: entry.ID, Title: entry.Title, Status: entry.EntryType})
		retrievalSeeds = append(retrievalSeeds, ManifestRetrievalSeed{Kind: "discovery_entry", ID: entry.ID, Query: entry.Title})
	}
	for _, thread := range threads {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "thread", ID: thread.ID, Title: thread.Title, Status: "active"})
		retrievalSeeds = append(retrievalSeeds, ManifestRetrievalSeed{Kind: "thread", ID: thread.ID, Query: thread.Title})
	}

	linked := map[string]any{
		"active_thread_ids":    collectThreadIDs(threads),
		"recent_report_ids":    collectReportIDs(reports),
		"recent_discovery_ids": collectDiscoveryIDs(discoveries),
	}

	status := map[string]any{
		"active_thread_count":    len(threads),
		"recent_report_count":    len(reports),
		"recent_discovery_count": len(discoveries),
	}

	records := map[string]any{
		"active_threads":     threads,
		"recent_reports":     reports,
		"recent_discoveries": discoveries,
	}

	return ManifestDeterministicBundle{
		Scope:          "global",
		ScopeRef:       map[string]string{"scope": "global"},
		LinkedEntities: linked,
		StatusSnapshot: status,
		SourceRefs:     sourceRefs,
		RetrievalSeeds: retrievalSeeds,
		Records:        records,
	}, nil
}

func (s *Store) BuildThreadManifestBundle(ctx context.Context, threadID string, limits ManifestBuildLimits) (ManifestDeterministicBundle, error) {
	thread, err := s.getThreadCore(ctx, threadID)
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	proposals, err := s.listThreadProposalSummaries(ctx, threadID, boundedLimit(limits.Proposals, 20))
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	reports, err := s.listReportsForThread(ctx, threadID, boundedLimit(limits.Reports, 10))
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	discoveries, err := s.listDiscoveriesForThread(ctx, threadID, boundedLimit(limits.Discoveries, 20))
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	experiment, err := s.getLatestExperimentForThread(ctx, threadID)
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	escalations, err := s.listCouncilEscalationsForThread(ctx, threadID, boundedLimit(limits.Proposals, 20))
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	activeProgram, hasActiveProgram, err := s.GetActiveThreadProgramState(ctx, threadID)
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}

	readyBacklogCount := 0
	blockedBacklogCount := 0
	activeRevisionRequestCount := 0
	for _, proposal := range proposals {
		if proposal.Status == "revision_requested" {
			activeRevisionRequestCount++
		}
	}
	if hasActiveProgram {
		for _, item := range activeProgram.Items {
			switch item.Status {
			case "ready":
				readyBacklogCount++
			case "blocked":
				blockedBacklogCount++
			}
		}
	}

	sourceRefs := []ManifestSourceRef{{Kind: "thread", ID: thread.ID, Title: thread.Title, Status: thread.Status}}
	retrievalSeeds := []ManifestRetrievalSeed{{Kind: "thread", ID: thread.ID, Query: thread.Title}}
	for _, proposal := range proposals {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "proposal", ID: proposal.ID, Title: proposal.Title, Status: proposal.Status})
		retrievalSeeds = append(retrievalSeeds, ManifestRetrievalSeed{Kind: "proposal", ID: proposal.ID, Query: proposal.Title})
	}
	for _, report := range reports {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "report", ID: report.ID, Title: report.Title, Status: report.Status})
		retrievalSeeds = append(retrievalSeeds, ManifestRetrievalSeed{Kind: "report", ID: report.ID, Query: report.Title})
	}
	for _, entry := range discoveries {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "discovery_entry", ID: entry.ID, Title: entry.Title, Status: entry.EntryType})
		retrievalSeeds = append(retrievalSeeds, ManifestRetrievalSeed{Kind: "discovery_entry", ID: entry.ID, Query: entry.Title})
	}
	for _, escalation := range escalations {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "council_escalation", ID: escalation.ID, Title: escalation.Summary, Status: escalation.Status})
	}
	if experiment != nil {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "experiment", ID: experiment.Experiment.ID, Title: experiment.Experiment.Name, Status: experiment.Experiment.Status})
		retrievalSeeds = append(retrievalSeeds, ManifestRetrievalSeed{Kind: "experiment", ID: experiment.Experiment.ID, Query: experiment.Experiment.Name})
	}
	if hasActiveProgram {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "thread_program_plan", ID: activeProgram.Plan.ID, Title: activeProgram.Plan.Summary, Status: activeProgram.Plan.Status})
		for _, item := range activeProgram.Items {
			sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "thread_backlog_item", ID: item.ID, Title: item.Title, Status: item.Status})
		}
	}

	linked := map[string]any{
		"thread_id":                    thread.ID,
		"proposal_ids":                 collectProposalIDs(proposals),
		"latest_report_id":             latestReportID(reports),
		"latest_experiment_id":         latestExperimentID(experiment),
		"latest_council_escalation_id": latestEscalationID(escalations),
		"active_program_plan_id":       activeProgramPlanID(hasActiveProgram, activeProgram),
	}
	status := map[string]any{
		"thread_status":                 thread.Status,
		"proposal_count":                len(proposals),
		"report_count":                  len(reports),
		"discovery_entry_count":         len(discoveries),
		"active_escalation_count":       len(escalations),
		"has_active_program":            hasActiveProgram,
		"ready_backlog_count":           readyBacklogCount,
		"blocked_backlog_count":         blockedBacklogCount,
		"active_revision_request_count": activeRevisionRequestCount,
	}
	records := map[string]any{
		"thread":              thread,
		"proposals":           proposals,
		"recent_reports":      reports,
		"recent_discoveries":  discoveries,
		"latest_experiment":   experiment,
		"council_escalations": escalations,
		"active_program":      activeProgramOrNil(hasActiveProgram, activeProgram),
	}

	return ManifestDeterministicBundle{
		Scope:          "thread",
		ScopeRef:       map[string]string{"thread_id": thread.ID},
		LinkedEntities: linked,
		StatusSnapshot: status,
		SourceRefs:     sourceRefs,
		RetrievalSeeds: retrievalSeeds,
		Records:        records,
	}, nil
}

func (s *Store) BuildProposalManifestBundle(ctx context.Context, proposalID string, limits ManifestBuildLimits) (ManifestDeterministicBundle, error) {
	proposal, thread, sourceItem, err := s.getProposalManifestCore(ctx, proposalID)
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	reviews, err := s.listProposalReviewsByProposal(ctx, proposalID, boundedLimit(limits.Reviews, 12))
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	reports, err := s.listReportsForProposal(ctx, proposalID, boundedLimit(limits.Reports, 5))
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	discoveries, err := s.listDiscoveriesForProposal(ctx, proposalID, boundedLimit(limits.Discoveries, 12))
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	escalations, err := s.ListCouncilEscalations(ctx, ListCouncilEscalationsParams{
		Limit:      boundedLimit(limits.Reviews, 6),
		ProposalID: proposalID,
	})
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	votes, err := s.ListCouncilVotes(ctx, ListCouncilVotesParams{
		Limit:      boundedLimit(limits.Votes, 18),
		ProposalID: proposalID,
	})
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	findings, err := s.listScoutFindingsForResearchItem(ctx, proposal.SourceResearchItemID)
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	taste, err := s.getLatestTasteScore(ctx, proposal.SourceResearchItemID)
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}
	experiment, err := s.getLatestExperimentForProposal(ctx, proposalID)
	if err != nil {
		return ManifestDeterministicBundle{}, err
	}

	sourceRefs := []ManifestSourceRef{
		{Kind: "proposal", ID: proposal.ID, Title: proposal.Title, Status: proposal.Status},
		{Kind: "thread", ID: thread.ID, Title: thread.Title, Status: thread.Status},
	}
	retrievalSeeds := []ManifestRetrievalSeed{
		{Kind: "proposal", ID: proposal.ID, Query: proposal.Title},
		{Kind: "thread", ID: thread.ID, Query: thread.Title},
	}
	if sourceItem != nil {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "research_item", ID: sourceItem.ID, Title: sourceItem.Title, Status: sourceItem.Status})
		retrievalSeeds = append(retrievalSeeds,
			ManifestRetrievalSeed{Kind: "research_item", ID: sourceItem.ID, Query: sourceItem.Title},
			ManifestRetrievalSeed{Kind: "research_item", ID: sourceItem.ID, Query: sourceItem.CanonicalURL},
		)
	}
	for _, review := range reviews {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "proposal_review", ID: review.ID, Title: review.ReviewerRole, Status: review.Recommendation})
	}
	for _, escalation := range escalations {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "council_escalation", ID: escalation.ID, Title: escalation.Summary, Status: escalation.Status})
	}
	for _, vote := range votes {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "council_vote", ID: vote.ID, Title: vote.CouncilRole, Status: vote.Recommendation})
	}
	for _, report := range reports {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "report", ID: report.ID, Title: report.Title, Status: report.Status})
		retrievalSeeds = append(retrievalSeeds, ManifestRetrievalSeed{Kind: "report", ID: report.ID, Query: report.Title})
	}
	for _, entry := range discoveries {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "discovery_entry", ID: entry.ID, Title: entry.Title, Status: entry.EntryType})
		retrievalSeeds = append(retrievalSeeds, ManifestRetrievalSeed{Kind: "discovery_entry", ID: entry.ID, Query: entry.Title})
	}
	if experiment != nil {
		sourceRefs = append(sourceRefs, ManifestSourceRef{Kind: "experiment", ID: experiment.Experiment.ID, Title: experiment.Experiment.Name, Status: experiment.Experiment.Status})
		retrievalSeeds = append(retrievalSeeds, ManifestRetrievalSeed{Kind: "experiment", ID: experiment.Experiment.ID, Query: experiment.Experiment.Name})
	}

	linked := map[string]any{
		"proposal_id":                  proposal.ID,
		"thread_id":                    thread.ID,
		"source_research_item_id":      derefString(sourceItemID(sourceItem)),
		"latest_report_id":             latestReportID(reports),
		"latest_experiment_id":         latestExperimentID(experiment),
		"latest_experiment_run_id":     latestExperimentRunID(experiment),
		"latest_council_escalation_id": latestEscalationID(escalations),
	}
	status := map[string]any{
		"proposal_status":       proposal.Status,
		"thread_status":         thread.Status,
		"source_item_status":    sourceItemStatus(sourceItem),
		"review_count":          len(reviews),
		"council_vote_count":    len(votes),
		"report_count":          len(reports),
		"discovery_entry_count": len(discoveries),
		"has_pdf_artifact":      sourceItemHasPDF(sourceItem),
		"has_full_text":         sourceItemHasFullText(sourceItem),
	}
	records := map[string]any{
		"proposal":             proposal,
		"thread":               thread,
		"source_research_item": sourceItem,
		"scout_findings":       findings,
		"taste_score":          taste,
		"proposal_reviews":     reviews,
		"council_escalations":  escalations,
		"council_votes":        votes,
		"latest_experiment":    experiment,
		"recent_reports":       reports,
		"recent_discoveries":   discoveries,
	}

	return ManifestDeterministicBundle{
		Scope:          "proposal",
		ScopeRef:       map[string]string{"proposal_id": proposal.ID, "thread_id": thread.ID},
		LinkedEntities: linked,
		StatusSnapshot: status,
		SourceRefs:     sourceRefs,
		RetrievalSeeds: retrievalSeeds,
		Records:        records,
	}, nil
}

func (s *Store) ListManifestTargetsForResearchItem(ctx context.Context, researchItemID string) (ManifestTargets, error) {
	if s.db == nil {
		return ManifestTargets{}, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT DISTINCT thread_id::text
		FROM thread_items
		WHERE research_item_id = $1::uuid
	`, researchItemID)
	if err != nil {
		return ManifestTargets{}, fmt.Errorf("list thread manifest targets: %w", err)
	}
	defer rows.Close()

	targets := ManifestTargets{
		ThreadIDs:   make([]string, 0),
		ProposalIDs: make([]string, 0),
	}
	for rows.Next() {
		var threadID string
		if err := rows.Scan(&threadID); err != nil {
			return ManifestTargets{}, fmt.Errorf("scan thread manifest target: %w", err)
		}
		targets.ThreadIDs = append(targets.ThreadIDs, threadID)
	}
	if err := rows.Err(); err != nil {
		return ManifestTargets{}, fmt.Errorf("iterate thread manifest targets: %w", err)
	}

	proposalRows, err := s.db.Query(ctx, `
		SELECT id::text
		FROM proposals
		WHERE source_research_item_id = $1::uuid
		  AND status IN ('draft', 'under_review', 'revision_requested', 'council_required', 'human_gate_required', 'approved', 'scheduled')
	`, researchItemID)
	if err != nil {
		return ManifestTargets{}, fmt.Errorf("list proposal manifest targets: %w", err)
	}
	defer proposalRows.Close()
	for proposalRows.Next() {
		var proposalID string
		if err := proposalRows.Scan(&proposalID); err != nil {
			return ManifestTargets{}, fmt.Errorf("scan proposal manifest target: %w", err)
		}
		targets.ProposalIDs = append(targets.ProposalIDs, proposalID)
	}
	if err := proposalRows.Err(); err != nil {
		return ManifestTargets{}, fmt.Errorf("iterate proposal manifest targets: %w", err)
	}

	return targets, nil
}

func (s *Store) getThreadCore(ctx context.Context, threadID string) (ManifestThreadCore, error) {
	if s.db == nil {
		return ManifestThreadCore{}, fmt.Errorf("database not configured")
	}

	var thread ManifestThreadCore
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			slug,
			title,
			goal,
			status,
			priority,
			domain,
			CASE WHEN current_manifest_id IS NULL THEN NULL ELSE current_manifest_id::text END,
			metadata,
			created_at,
			updated_at
		FROM research_threads
		WHERE id = $1::uuid
	`, threadID).Scan(
		&thread.ID,
		&thread.Slug,
		&thread.Title,
		&thread.Goal,
		&thread.Status,
		&thread.Priority,
		&thread.Domain,
		&thread.CurrentManifestID,
		&thread.MetadataJSON,
		&thread.CreatedAt,
		&thread.UpdatedAt,
	)
	if err != nil {
		return ManifestThreadCore{}, fmt.Errorf("get thread core: %w", err)
	}
	return thread, nil
}

func (s *Store) getProposalManifestCore(ctx context.Context, proposalID string) (ProposalManifestCore, ManifestThreadCore, *ManifestResearchItemCore, error) {
	if s.db == nil {
		return ProposalManifestCore{}, ManifestThreadCore{}, nil, fmt.Errorf("database not configured")
	}

	var proposal ProposalManifestCore
	var thread ManifestThreadCore
	var sourceID *string
	var sourceItem ManifestResearchItemCore
	var sourceFound bool

	err := s.db.QueryRow(ctx, `
		SELECT
			p.id::text,
			p.thread_id::text,
			CASE WHEN p.source_research_item_id IS NULL THEN NULL ELSE p.source_research_item_id::text END,
			p.title,
			p.summary,
			p.hypothesis,
			p.status,
			p.approved_by,
			p.execution_plan,
			p.evaluation_plan,
			p.compute_estimate,
			p.risk_assessment,
			p.success_criteria_json,
			p.created_at,
			p.updated_at,
			t.id::text,
			t.slug,
			t.title,
			t.goal,
			t.status,
			t.priority,
			t.domain,
			CASE WHEN t.current_manifest_id IS NULL THEN NULL ELSE t.current_manifest_id::text END,
			t.metadata,
			t.created_at,
			t.updated_at
		FROM proposals p
		JOIN research_threads t ON t.id = p.thread_id
		WHERE p.id = $1::uuid
	`, proposalID).Scan(
		&proposal.ID,
		&proposal.ThreadID,
		&sourceID,
		&proposal.Title,
		&proposal.Summary,
		&proposal.Hypothesis,
		&proposal.Status,
		&proposal.ApprovedBy,
		&proposal.ExecutionPlanJSON,
		&proposal.EvaluationPlanJSON,
		&proposal.ComputeEstimateJSON,
		&proposal.RiskAssessmentJSON,
		&proposal.SuccessCriteriaJSON,
		&proposal.CreatedAt,
		&proposal.UpdatedAt,
		&thread.ID,
		&thread.Slug,
		&thread.Title,
		&thread.Goal,
		&thread.Status,
		&thread.Priority,
		&thread.Domain,
		&thread.CurrentManifestID,
		&thread.MetadataJSON,
		&thread.CreatedAt,
		&thread.UpdatedAt,
	)
	if err != nil {
		return ProposalManifestCore{}, ManifestThreadCore{}, nil, fmt.Errorf("get proposal manifest core: %w", err)
	}
	proposal.SourceResearchItemID = sourceID

	if sourceID != nil && *sourceID != "" {
		err := s.db.QueryRow(ctx, `
			SELECT
				ri.id::text,
				ri.kind,
				ri.source,
				ri.title,
				ri.summary,
				ri.canonical_url,
				ri.status,
				ri.domain,
				ri.published_at,
				ri.tags,
				ri.metadata,
				EXISTS (
					SELECT 1 FROM artifacts a
					WHERE a.owner_kind = 'research_item'
					  AND a.owner_id = ri.id
					  AND a.artifact_kind = 'source_pdf'
				) AS has_pdf_artifact,
				EXISTS (
					SELECT 1 FROM source_documents sd
					WHERE sd.research_item_id = ri.id
					  AND sd.content_type = 'full_text'
				) AS has_full_text,
				COALESCE((
					SELECT LEFT(sd.extracted_text, 12000)
					FROM source_documents sd
					WHERE sd.research_item_id = ri.id
					  AND sd.content_type = 'full_text'
					ORDER BY sd.created_at DESC
					LIMIT 1
				), '')
			FROM research_items ri
			WHERE ri.id = $1::uuid
		`, *sourceID).Scan(
			&sourceItem.ID,
			&sourceItem.Kind,
			&sourceItem.Source,
			&sourceItem.Title,
			&sourceItem.Summary,
			&sourceItem.CanonicalURL,
			&sourceItem.Status,
			&sourceItem.Domain,
			&sourceItem.PublishedAt,
			&sourceItem.TagsJSON,
			&sourceItem.MetadataJSON,
			&sourceItem.HasPDFArtifact,
			&sourceItem.HasFullText,
			&sourceItem.FullTextSnippet,
		)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return ProposalManifestCore{}, ManifestThreadCore{}, nil, fmt.Errorf("get source research item manifest core: %w", err)
		}
		sourceFound = err == nil
	}

	if !sourceFound {
		return proposal, thread, nil, nil
	}
	return proposal, thread, &sourceItem, nil
}

func (s *Store) listThreadProposalSummaries(ctx context.Context, threadID string, limit int) ([]ManifestProposalListItem, error) {
	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			title,
			status,
			CASE WHEN current_manifest_id IS NULL THEN NULL ELSE current_manifest_id::text END,
			updated_at,
			approved_by
		FROM proposals
		WHERE thread_id = $1::uuid
		ORDER BY updated_at DESC
		LIMIT $2
	`, threadID, limit)
	if err != nil {
		return nil, fmt.Errorf("list thread proposals: %w", err)
	}
	defer rows.Close()

	out := make([]ManifestProposalListItem, 0)
	for rows.Next() {
		var item ManifestProposalListItem
		if err := rows.Scan(&item.ID, &item.Title, &item.Status, &item.CurrentManifestID, &item.UpdatedAt, &item.ApprovedBy); err != nil {
			return nil, fmt.Errorf("scan thread proposal summary: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) listProposalReviewsByProposal(ctx context.Context, proposalID string, limit int) ([]ProposalReview, error) {
	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			proposal_id::text,
			reviewer_role,
			model_provider,
			model_name,
			primary_axis,
			recommendation,
			created_at
		FROM proposal_reviews
		WHERE proposal_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT $2
	`, proposalID, limit)
	if err != nil {
		return nil, fmt.Errorf("list proposal reviews by proposal: %w", err)
	}
	defer rows.Close()
	out := make([]ProposalReview, 0)
	for rows.Next() {
		var item ProposalReview
		if err := rows.Scan(&item.ID, &item.ProposalID, &item.ReviewerRole, &item.ModelProvider, &item.ModelName, &item.PrimaryAxis, &item.Recommendation, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan proposal review summary: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) listReportsForThread(ctx context.Context, threadID string, limit int) ([]Report, error) {
	return s.listReportsByClause(ctx, "thread_id = $1::uuid", threadID, limit)
}

func (s *Store) listReportsForProposal(ctx context.Context, proposalID string, limit int) ([]Report, error) {
	return s.listReportsByClause(ctx, "proposal_id = $1::uuid", proposalID, limit)
}

func (s *Store) listReportsByClause(ctx context.Context, clause, id string, limit int) ([]Report, error) {
	rows, err := s.db.Query(ctx, fmt.Sprintf(`
		SELECT
			id::text,
			thread_id::text,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
			title,
			summary,
			recommended_next_steps,
			status,
			storage_uri,
			created_at,
			updated_at
		FROM reports
		WHERE %s
		  AND status = 'published'
		ORDER BY updated_at DESC
		LIMIT $2
	`, clause), id, limit)
	if err != nil {
		return nil, fmt.Errorf("list reports by clause: %w", err)
	}
	defer rows.Close()
	out := make([]Report, 0)
	for rows.Next() {
		var report Report
		if err := rows.Scan(&report.ID, &report.ThreadID, &report.ProposalID, &report.ExperimentID, &report.Title, &report.Summary, &report.RecommendedNextStepsJSON, &report.Status, &report.StorageURI, &report.CreatedAt, &report.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan report by clause: %w", err)
		}
		out = append(out, report)
	}
	return out, rows.Err()
}

func (s *Store) listDiscoveriesForThread(ctx context.Context, threadID string, limit int) ([]DiscoveryEntry, error) {
	return s.listDiscoveriesByClause(ctx, "thread_id = $1::uuid", threadID, limit)
}

func (s *Store) listDiscoveriesForProposal(ctx context.Context, proposalID string, limit int) ([]DiscoveryEntry, error) {
	return s.listDiscoveriesByClause(ctx, "proposal_id = $1::uuid", proposalID, limit)
}

func (s *Store) listDiscoveriesByClause(ctx context.Context, clause, id string, limit int) ([]DiscoveryEntry, error) {
	rows, err := s.db.Query(ctx, fmt.Sprintf(`
		SELECT
			id::text,
			CASE WHEN thread_id IS NULL THEN NULL ELSE thread_id::text END,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_run_id IS NULL THEN NULL ELSE experiment_run_id::text END,
			source_workflow,
			entry_type,
			title,
			body,
			created_at
		FROM discovery_entries
		WHERE %s
		ORDER BY created_at DESC
		LIMIT $2
	`, clause), id, limit)
	if err != nil {
		return nil, fmt.Errorf("list discoveries by clause: %w", err)
	}
	defer rows.Close()
	out := make([]DiscoveryEntry, 0)
	for rows.Next() {
		var entry DiscoveryEntry
		if err := rows.Scan(&entry.ID, &entry.ThreadID, &entry.ProposalID, &entry.ExperimentRunID, &entry.SourceWorkflow, &entry.EntryType, &entry.Title, &entry.Body, &entry.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan discovery by clause: %w", err)
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

func (s *Store) listScoutFindingsForResearchItem(ctx context.Context, researchItemID *string) ([]ScoutFinding, error) {
	if researchItemID == nil || *researchItemID == "" {
		return nil, nil
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			research_item_id::text,
			scout_key,
			scout_label,
			recommendation,
			relevance_score,
			novelty_score,
			urgency_score,
			confidence,
			rationale,
			created_at,
			updated_at
		FROM scout_findings
		WHERE research_item_id = $1::uuid
		ORDER BY updated_at DESC
	`, *researchItemID)
	if err != nil {
		return nil, fmt.Errorf("list scout findings for research item: %w", err)
	}
	defer rows.Close()
	out := make([]ScoutFinding, 0)
	for rows.Next() {
		var finding ScoutFinding
		if err := rows.Scan(&finding.ID, &finding.ResearchItemID, &finding.ScoutKey, &finding.ScoutLabel, &finding.Recommendation, &finding.RelevanceScore, &finding.NoveltyScore, &finding.UrgencyScore, &finding.Confidence, &finding.Rationale, &finding.CreatedAt, &finding.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan scout finding for research item: %w", err)
		}
		out = append(out, finding)
	}
	return out, rows.Err()
}

func (s *Store) getLatestTasteScore(ctx context.Context, researchItemID *string) (*ManifestTasteScore, error) {
	if researchItemID == nil || *researchItemID == "" {
		return nil, nil
	}
	var score ManifestTasteScore
	err := s.db.QueryRow(ctx, `
		SELECT
			tsv.name,
			ts.final_score,
			ts.confidence,
			ts.signals
		FROM taste_scores ts
		JOIN taste_score_versions tsv ON tsv.id = ts.version_id
		WHERE ts.target_kind = 'research_item'
		  AND ts.target_id = $1::uuid
		ORDER BY ts.scored_at DESC
		LIMIT 1
	`, *researchItemID).Scan(&score.VersionName, &score.FinalScore, &score.Confidence, &score.SignalsJSON)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get latest taste score: %w", err)
	}
	return &score, nil
}

func (s *Store) getLatestExperimentForProposal(ctx context.Context, proposalID string) (*ManifestExperimentSummary, error) {
	var experimentID string
	err := s.db.QueryRow(ctx, `
		SELECT id::text
		FROM experiments
		WHERE proposal_id = $1::uuid
		ORDER BY updated_at DESC
		LIMIT 1
	`, proposalID).Scan(&experimentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("lookup latest experiment for proposal: %w", err)
	}
	detail, err := s.GetExperimentDetail(ctx, experimentID)
	if err != nil {
		return nil, err
	}
	return &ManifestExperimentSummary{Experiment: detail.Experiment, Runs: detail.Runs}, nil
}

func (s *Store) getLatestExperimentForThread(ctx context.Context, threadID string) (*ManifestExperimentSummary, error) {
	var experimentID string
	err := s.db.QueryRow(ctx, `
		SELECT id::text
		FROM experiments
		WHERE thread_id = $1::uuid
		ORDER BY updated_at DESC
		LIMIT 1
	`, threadID).Scan(&experimentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("lookup latest experiment for thread: %w", err)
	}
	detail, err := s.GetExperimentDetail(ctx, experimentID)
	if err != nil {
		return nil, err
	}
	return &ManifestExperimentSummary{Experiment: detail.Experiment, Runs: detail.Runs}, nil
}

func (s *Store) listCouncilEscalationsForThread(ctx context.Context, threadID string, limit int) ([]CouncilEscalation, error) {
	rows, err := s.db.Query(ctx, `
		SELECT
			ce.id::text,
			ce.proposal_id::text,
			ce.route,
			ce.status,
			ce.reasons,
			ce.summary,
			ce.evidence,
			ce.current_round,
			ce.final_recommendation,
			ce.resolved_by,
			ce.created_at,
			ce.updated_at
		FROM council_escalations ce
		JOIN proposals p ON p.id = ce.proposal_id
		WHERE p.thread_id = $1::uuid
		ORDER BY ce.updated_at DESC, ce.created_at DESC
		LIMIT $2
	`, threadID, limit)
	if err != nil {
		return nil, fmt.Errorf("list council escalations for thread: %w", err)
	}
	defer rows.Close()
	out := make([]CouncilEscalation, 0)
	for rows.Next() {
		var item CouncilEscalation
		if err := rows.Scan(&item.ID, &item.ProposalID, &item.Route, &item.Status, &item.ReasonsJSON, &item.Summary, &item.EvidenceJSON, &item.CurrentRound, &item.FinalRecommendation, &item.ResolvedBy, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan council escalation for thread: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func boundedLimit(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}

func collectThreadIDs(threads []ThreadSummary) []string {
	out := make([]string, 0, len(threads))
	for _, thread := range threads {
		out = append(out, thread.ID)
	}
	return out
}

func collectReportIDs(reports []Report) []string {
	out := make([]string, 0, len(reports))
	for _, report := range reports {
		out = append(out, report.ID)
	}
	return out
}

func collectDiscoveryIDs(entries []DiscoveryEntry) []string {
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry.ID)
	}
	return out
}

func collectProposalIDs(proposals []ManifestProposalListItem) []string {
	out := make([]string, 0, len(proposals))
	for _, proposal := range proposals {
		out = append(out, proposal.ID)
	}
	return out
}

func latestReportID(reports []Report) string {
	if len(reports) == 0 {
		return ""
	}
	return reports[0].ID
}

func latestEscalationID(escalations []CouncilEscalation) string {
	if len(escalations) == 0 {
		return ""
	}
	return escalations[0].ID
}

func latestExperimentID(experiment *ManifestExperimentSummary) string {
	if experiment == nil {
		return ""
	}
	return experiment.Experiment.ID
}

func latestExperimentRunID(experiment *ManifestExperimentSummary) string {
	if experiment == nil || len(experiment.Runs) == 0 {
		return ""
	}
	return experiment.Runs[0].ID
}

func activeProgramPlanID(ok bool, state ThreadProgramState) string {
	if !ok {
		return ""
	}
	return state.Plan.ID
}

func activeProgramOrNil(ok bool, state ThreadProgramState) any {
	if !ok {
		return nil
	}
	return state
}

func sourceItemID(item *ManifestResearchItemCore) *string {
	if item == nil || item.ID == "" {
		return nil
	}
	return &item.ID
}

func sourceItemStatus(item *ManifestResearchItemCore) string {
	if item == nil {
		return ""
	}
	return item.Status
}

func sourceItemHasPDF(item *ManifestResearchItemCore) bool {
	return item != nil && item.HasPDFArtifact
}

func sourceItemHasFullText(item *ManifestResearchItemCore) bool {
	return item != nil && item.HasFullText
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
