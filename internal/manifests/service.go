package manifests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
)

const (
	defaultProposalManifestTokens = 3000
	defaultThreadManifestTokens   = 3000
	defaultGlobalManifestTokens   = 1500
	defaultContextTokenCeiling    = 10000
	defaultChunkTailLimit         = 8
	defaultReportTailLimit        = 4
)

type Rebuilder interface {
	Rebuild(context.Context, RebuildRequest) (RebuildResult, error)
}

type ContextBuilder interface {
	AssembleContext(context.Context, ContextRequest) (ContextResult, error)
}

type RebuildRequest struct {
	Scope      string  `json:"scope"`
	ThreadID   *string `json:"thread_id,omitempty"`
	ProposalID *string `json:"proposal_id,omitempty"`
	Reason     string  `json:"reason,omitempty"`
	Force      bool    `json:"force,omitempty"`
}

type RebuildResult struct {
	Published bool               `json:"published"`
	Manifest  *research.Manifest `json:"manifest"`
}

type ContextRequest struct {
	Scope      string  `json:"scope"`
	ThreadID   *string `json:"thread_id,omitempty"`
	ProposalID *string `json:"proposal_id,omitempty"`
	Query      string  `json:"query,omitempty"`
}

type ContextResult struct {
	Scope         string                     `json:"scope"`
	AssembledText string                     `json:"assembled_text"`
	Manifests     []*research.Manifest       `json:"manifests"`
	Chunks        []research.MemorySearchHit `json:"chunks"`
	Reports       []research.ReportSearchHit `json:"reports"`
}

type ManifestPayload struct {
	Scope           string                           `json:"scope"`
	ScopeRef        map[string]string                `json:"scope_ref"`
	LinkedEntities  map[string]any                   `json:"linked_entities"`
	StatusSnapshot  map[string]any                   `json:"status_snapshot"`
	SourceRefs      []research.ManifestSourceRef     `json:"source_refs"`
	RetrievalSeeds  []research.ManifestRetrievalSeed `json:"retrieval_seeds"`
	Records         map[string]any                   `json:"records"`
	Summary         string                           `json:"summary"`
	KeyFacts        []string                         `json:"key_facts"`
	Risks           []string                         `json:"risks"`
	OpenQuestions   []string                         `json:"open_questions"`
	RecentLearnings []string                         `json:"recent_learnings"`
	NextActions     []string                         `json:"next_actions"`
}

type synthesisResult struct {
	Summary         string
	KeyFacts        []string
	Risks           []string
	OpenQuestions   []string
	RecentLearnings []string
	NextActions     []string
	Call            *providers.AnalysisCall
}

type Service struct {
	logger   *slog.Logger
	research *research.Store
	storage  *storage.LocalStore
	analyzer providers.AnalysisProvider
	searcher memory.Searcher
}

func NewService(logger *slog.Logger, researchStore *research.Store, artifactStore *storage.LocalStore, extras ...any) *Service {
	service := &Service{
		logger:   logger,
		research: researchStore,
		storage:  artifactStore,
	}
	for _, extra := range extras {
		switch typed := extra.(type) {
		case providers.AnalysisProvider:
			service.analyzer = typed
		case memory.Searcher:
			service.searcher = typed
		}
	}
	return service
}

func (s *Service) Rebuild(ctx context.Context, req RebuildRequest) (RebuildResult, error) {
	if s.research == nil {
		return RebuildResult{}, fmt.Errorf("manifest service not configured")
	}

	scope, threadID, proposalID, err := normalizeManifestScope(req.Scope, req.ThreadID, req.ProposalID)
	if err != nil {
		return RebuildResult{}, err
	}

	bundle, err := s.loadBundle(ctx, scope, threadID, proposalID)
	if err != nil {
		return RebuildResult{}, err
	}
	if len(bundle.SourceRefs) == 0 && !req.Force {
		return RebuildResult{Published: false, Manifest: nil}, nil
	}

	synthesis, err := s.synthesize(ctx, bundle)
	if err != nil {
		return RebuildResult{}, err
	}
	if _, err := llmtrace.Persist(ctx, s.research, manifestPromptVersionParams(), synthesis.Call); err != nil {
		return RebuildResult{}, fmt.Errorf("persist manifest llm trace: %w", err)
	}

	payload := ManifestPayload{
		Scope:           bundle.Scope,
		ScopeRef:        bundle.ScopeRef,
		LinkedEntities:  bundle.LinkedEntities,
		StatusSnapshot:  bundle.StatusSnapshot,
		SourceRefs:      bundle.SourceRefs,
		RetrievalSeeds:  bundle.RetrievalSeeds,
		Records:         bundle.Records,
		Summary:         synthesis.Summary,
		KeyFacts:        synthesis.KeyFacts,
		Risks:           synthesis.Risks,
		OpenQuestions:   synthesis.OpenQuestions,
		RecentLearnings: synthesis.RecentLearnings,
		NextActions:     synthesis.NextActions,
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return RebuildResult{}, fmt.Errorf("marshal manifest payload: %w", err)
	}

	latest, ok, err := s.research.GetLatestManifest(ctx, scope, threadID, proposalID)
	if err != nil {
		return RebuildResult{}, err
	}
	if ok && !req.Force && jsonEqual(latest.PayloadJSON, payloadJSON) {
		return RebuildResult{Published: false, Manifest: &latest}, nil
	}

	version, err := s.research.NextManifestVersion(ctx, scope, threadID, proposalID)
	if err != nil {
		return RebuildResult{}, err
	}

	markdown, metadataJSON, sourceRefsJSON, err := s.buildArtifactPayload(version, payload, req.Reason)
	if err != nil {
		return RebuildResult{}, err
	}

	storagePath := manifestArtifactPath(scope, version, threadID, proposalID)
	storageURI, checksum, sizeBytes, err := s.saveArtifact(ctx, storagePath, []byte(markdown))
	if err != nil {
		return RebuildResult{}, err
	}

	manifest, err := s.research.CreateManifest(ctx, research.CreateManifestParams{
		Scope:          scope,
		ThreadID:       threadID,
		ProposalID:     proposalID,
		Version:        version,
		Status:         "published",
		Summary:        payload.Summary,
		StorageURI:     storageURI,
		PayloadJSON:    payloadJSON,
		SourceRefsJSON: sourceRefsJSON,
		MetadataJSON:   metadataJSON,
	})
	if err != nil {
		return RebuildResult{}, err
	}

	if err := s.research.UpsertArtifact(ctx, research.UpsertArtifactParams{
		OwnerKind:    "manifest",
		OwnerID:      manifest.ID,
		ArtifactKind: "manifest",
		StorageURI:   storageURI,
		ContentType:  "text/markdown",
		Checksum:     checksum,
		SizeBytes:    sizeBytes,
		MetadataJSON: metadataJSON,
	}); err != nil {
		return RebuildResult{}, err
	}

	return RebuildResult{Published: true, Manifest: &manifest}, nil
}

func (s *Service) AssembleContext(ctx context.Context, req ContextRequest) (ContextResult, error) {
	scope, threadID, proposalID, err := normalizeManifestScope(req.Scope, req.ThreadID, req.ProposalID)
	if err != nil {
		return ContextResult{}, err
	}

	manifests := make([]*research.Manifest, 0, 3)
	var chunks []research.MemorySearchHit
	var reports []research.ReportSearchHit

	var builder strings.Builder
	switch scope {
	case "proposal":
		if proposalID != nil {
			if manifest, ok, err := s.research.GetLatestManifest(ctx, "proposal", nil, proposalID); err != nil {
				return ContextResult{}, err
			} else if ok {
				manifests = append(manifests, &manifest)
				builder.WriteString(renderManifestExcerpt("proposal", manifest.PayloadJSON, defaultProposalManifestTokens))
			}
		}
		if threadID != nil {
			if manifest, ok, err := s.research.GetLatestManifest(ctx, "thread", threadID, nil); err != nil {
				return ContextResult{}, err
			} else if ok {
				manifests = append(manifests, &manifest)
				builder.WriteString("\n\n")
				builder.WriteString(renderManifestExcerpt("thread", manifest.PayloadJSON, defaultThreadManifestTokens))
			}
		}
		if manifest, ok, err := s.research.GetLatestManifest(ctx, "global", nil, nil); err != nil {
			return ContextResult{}, err
		} else if ok {
			manifests = append(manifests, &manifest)
			builder.WriteString("\n\n")
			builder.WriteString(renderManifestExcerpt("global", manifest.PayloadJSON, defaultGlobalManifestTokens))
		}
	case "thread":
		if threadID != nil {
			if manifest, ok, err := s.research.GetLatestManifest(ctx, "thread", threadID, nil); err != nil {
				return ContextResult{}, err
			} else if ok {
				manifests = append(manifests, &manifest)
				builder.WriteString(renderManifestExcerpt("thread", manifest.PayloadJSON, defaultThreadManifestTokens))
			}
		}
		if manifest, ok, err := s.research.GetLatestManifest(ctx, "global", nil, nil); err != nil {
			return ContextResult{}, err
		} else if ok {
			manifests = append(manifests, &manifest)
			builder.WriteString("\n\n")
			builder.WriteString(renderManifestExcerpt("global", manifest.PayloadJSON, defaultGlobalManifestTokens))
		}
	default:
		if manifest, ok, err := s.research.GetLatestManifest(ctx, "global", nil, nil); err != nil {
			return ContextResult{}, err
		} else if ok {
			manifests = append(manifests, &manifest)
			builder.WriteString(renderManifestExcerpt("global", manifest.PayloadJSON, defaultGlobalManifestTokens))
		}
	}

	assembled := strings.TrimSpace(builder.String())
	if s.searcher != nil && len(manifests) > 0 {
		query := strings.TrimSpace(req.Query)
		if query == "" {
			query = manifestSeedQuery(manifests[0].PayloadJSON)
		}
		if query != "" {
			searchResult, err := s.searcher.Search(ctx, memory.SearchRequest{Query: query, Limit: defaultChunkTailLimit})
			if err == nil {
				chunks = trimChunks(searchResult.Chunks, defaultChunkTailLimit)
				reports = trimReports(searchResult.Reports, defaultReportTailLimit)
				tail := renderRetrievalTail(chunks, reports)
				assembled = trimContext(strings.TrimSpace(assembled+"\n\n"+tail), defaultContextTokenCeiling)
			}
		}
	}

	return ContextResult{
		Scope:         scope,
		AssembledText: trimContext(assembled, defaultContextTokenCeiling),
		Manifests:     manifests,
		Chunks:        chunks,
		Reports:       reports,
	}, nil
}

func (s *Service) loadBundle(ctx context.Context, scope string, threadID, proposalID *string) (research.ManifestDeterministicBundle, error) {
	limits := research.ManifestBuildLimits{
		Reports:     10,
		Discoveries: 20,
		Threads:     10,
		Proposals:   20,
		Reviews:     12,
		Votes:       18,
	}
	switch scope {
	case "proposal":
		if proposalID == nil || *proposalID == "" {
			return research.ManifestDeterministicBundle{}, fmt.Errorf("proposal scope requires proposal_id")
		}
		return s.research.BuildProposalManifestBundle(ctx, *proposalID, limits)
	case "thread":
		if threadID == nil || *threadID == "" {
			return research.ManifestDeterministicBundle{}, fmt.Errorf("thread scope requires thread_id")
		}
		return s.research.BuildThreadManifestBundle(ctx, *threadID, limits)
	default:
		return s.research.BuildGlobalManifestBundle(ctx, limits)
	}
}

func (s *Service) synthesize(ctx context.Context, bundle research.ManifestDeterministicBundle) (synthesisResult, error) {
	if s.analyzer == nil {
		return deterministicSynthesis(bundle), nil
	}
	composed, err := s.analyzer.ComposeManifest(ctx, providers.ManifestComposeRequest{
		Scope:               bundle.Scope,
		ScopeRef:            bundle.ScopeRef,
		DeterministicBundle: bundle,
	})
	if err != nil {
		return synthesisResult{}, fmt.Errorf("compose manifest: %w", err)
	}
	return synthesisResult{
		Summary:         composed.Summary,
		KeyFacts:        composed.KeyFacts,
		Risks:           composed.Risks,
		OpenQuestions:   composed.OpenQuestions,
		RecentLearnings: composed.RecentLearnings,
		NextActions:     composed.NextActions,
		Call:            composed.Call,
	}, nil
}

func deterministicSynthesis(bundle research.ManifestDeterministicBundle) synthesisResult {
	linkedCount := len(bundle.SourceRefs)
	summary := fmt.Sprintf("%s manifest covering %d linked records.", strings.Title(bundle.Scope), linkedCount)
	keyFacts := []string{
		fmt.Sprintf("Scope: %s", bundle.Scope),
		fmt.Sprintf("Linked record count: %d", linkedCount),
	}
	if proposalID := bundle.ScopeRef["proposal_id"]; proposalID != "" {
		keyFacts = append(keyFacts, fmt.Sprintf("Proposal ID: %s", proposalID))
	}
	if threadID := bundle.ScopeRef["thread_id"]; threadID != "" {
		keyFacts = append(keyFacts, fmt.Sprintf("Thread ID: %s", threadID))
	}
	risks := []string{"Synthesis provider unavailable; using deterministic fallback manifest."}
	openQuestions := []string{"Which linked sources should be pulled into the next agent step?"}
	recentLearnings := []string{"Deterministic bundle built successfully from authoritative lab state."}
	nextActions := []string{"Refresh this manifest after the next workflow event affecting the same scope."}
	return synthesisResult{
		Summary:         summary,
		KeyFacts:        keyFacts,
		Risks:           risks,
		OpenQuestions:   openQuestions,
		RecentLearnings: recentLearnings,
		NextActions:     nextActions,
	}
}

func (s *Service) buildArtifactPayload(version int, payload ManifestPayload, reason string) (string, json.RawMessage, json.RawMessage, error) {
	sourceRefsJSON, err := json.Marshal(payload.SourceRefs)
	if err != nil {
		return "", nil, nil, fmt.Errorf("marshal manifest source refs: %w", err)
	}

	metadataJSON, err := json.Marshal(map[string]any{
		"scope":            payload.Scope,
		"scope_ref":        payload.ScopeRef,
		"source_ref_count": len(payload.SourceRefs),
		"generated_at":     time.Now().UTC().Format(time.RFC3339),
		"reason":           reason,
	})
	if err != nil {
		return "", nil, nil, fmt.Errorf("marshal manifest metadata: %w", err)
	}

	scopeTitle := strings.Title(payload.Scope)
	markdown := fmt.Sprintf(`# %s Manifest v%d

## Summary

%s

## Key Facts

%s

## Risks

%s

## Open Questions

%s

## Recent Learnings

%s

## Next Actions

%s
`,
		scopeTitle,
		version,
		payload.Summary,
		renderBullets(payload.KeyFacts),
		renderBullets(payload.Risks),
		renderBullets(payload.OpenQuestions),
		renderBullets(payload.RecentLearnings),
		renderBullets(payload.NextActions),
	)

	return markdown, metadataJSON, sourceRefsJSON, nil
}

func (s *Service) saveArtifact(ctx context.Context, relativePath string, data []byte) (string, string, int64, error) {
	if s.storage == nil {
		return "", "", 0, fmt.Errorf("artifact storage not configured")
	}

	storageURI, err := s.storage.Save(ctx, relativePath, data)
	if err != nil {
		return "", "", 0, err
	}

	sum := sha256.Sum256(data)
	return storageURI, hex.EncodeToString(sum[:]), int64(len(data)), nil
}

func manifestArtifactPath(scope string, version int, threadID, proposalID *string) string {
	switch scope {
	case "proposal":
		if proposalID != nil {
			return fmt.Sprintf("manifests/proposals/%s/v%d/manifest.md", *proposalID, version)
		}
	case "thread":
		if threadID != nil {
			return fmt.Sprintf("manifests/threads/%s/v%d/manifest.md", *threadID, version)
		}
	}
	return fmt.Sprintf("manifests/global/v%d/manifest.md", version)
}

func normalizeManifestScope(scope string, threadID, proposalID *string) (string, *string, *string, error) {
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope == "" {
		switch {
		case proposalID != nil && strings.TrimSpace(*proposalID) != "":
			scope = "proposal"
		case threadID != nil && strings.TrimSpace(*threadID) != "":
			scope = "thread"
		default:
			scope = "global"
		}
	}
	switch scope {
	case "global":
		return "global", nil, nil, nil
	case "thread":
		if threadID == nil || strings.TrimSpace(*threadID) == "" {
			return "", nil, nil, fmt.Errorf("thread scope requires thread_id")
		}
		return "thread", threadID, nil, nil
	case "proposal":
		if proposalID == nil || strings.TrimSpace(*proposalID) == "" {
			return "", nil, nil, fmt.Errorf("proposal scope requires proposal_id")
		}
		return "proposal", threadID, proposalID, nil
	default:
		return "", nil, nil, fmt.Errorf("unsupported manifest scope %q", scope)
	}
}

func renderBullets(items []string) string {
	if len(items) == 0 {
		return "- None"
	}
	lines := make([]string, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item) == "" {
			continue
		}
		lines = append(lines, "- "+strings.TrimSpace(item))
	}
	if len(lines) == 0 {
		return "- None"
	}
	return strings.Join(lines, "\n")
}

func renderManifestExcerpt(label string, payloadJSON []byte, budget int) string {
	if len(payloadJSON) == 0 {
		return ""
	}
	var payload ManifestPayload
	if err := json.Unmarshal(payloadJSON, &payload); err != nil {
		return trimContext(fmt.Sprintf("## %s Manifest\n%s", strings.Title(label), strings.TrimSpace(string(payloadJSON))), budget)
	}
	sections := []string{
		fmt.Sprintf("## %s Manifest", strings.Title(label)),
		fmt.Sprintf("Summary: %s", payload.Summary),
		fmt.Sprintf("Status Snapshot: %s", marshalInline(payload.StatusSnapshot)),
		fmt.Sprintf("Key Facts: %s", strings.Join(payload.KeyFacts, "; ")),
		fmt.Sprintf("Risks: %s", strings.Join(payload.Risks, "; ")),
		fmt.Sprintf("Open Questions: %s", strings.Join(payload.OpenQuestions, "; ")),
		fmt.Sprintf("Next Actions: %s", strings.Join(payload.NextActions, "; ")),
	}
	return trimContext(strings.Join(sections, "\n"), budget)
}

func renderRetrievalTail(chunks []research.MemorySearchHit, reports []research.ReportSearchHit) string {
	parts := make([]string, 0, len(chunks)+len(reports)+2)
	if len(chunks) > 0 {
		parts = append(parts, "## Retrieval Tail: Memory Chunks")
		for _, chunk := range chunks {
			parts = append(parts, fmt.Sprintf("- %s [%s]: %s", chunk.ResearchTitle, chunk.ContentType, trimContext(chunk.Content, 180)))
		}
	}
	if len(reports) > 0 {
		parts = append(parts, "## Retrieval Tail: Reports")
		for _, report := range reports {
			parts = append(parts, fmt.Sprintf("- %s: %s", report.Title, trimContext(report.Summary, 120)))
		}
	}
	return strings.Join(parts, "\n")
}

func trimContext(text string, maxTokens int) string {
	text = strings.TrimSpace(text)
	if maxTokens <= 0 || text == "" {
		return text
	}
	words := strings.Fields(text)
	if len(words) <= maxTokens {
		return text
	}
	return strings.Join(words[:maxTokens], " ")
}

func trimChunks(chunks []research.MemorySearchHit, limit int) []research.MemorySearchHit {
	if limit <= 0 || len(chunks) <= limit {
		return chunks
	}
	return chunks[:limit]
}

func trimReports(reports []research.ReportSearchHit, limit int) []research.ReportSearchHit {
	if limit <= 0 || len(reports) <= limit {
		return reports
	}
	return reports[:limit]
}

func manifestSeedQuery(payloadJSON []byte) string {
	if len(payloadJSON) == 0 {
		return ""
	}
	var payload ManifestPayload
	if err := json.Unmarshal(payloadJSON, &payload); err != nil {
		return ""
	}
	seeds := make([]string, 0, len(payload.RetrievalSeeds))
	for _, seed := range payload.RetrievalSeeds {
		if strings.TrimSpace(seed.Query) != "" {
			seeds = append(seeds, strings.TrimSpace(seed.Query))
		}
	}
	sort.Strings(seeds)
	if len(seeds) == 0 {
		return payload.Summary
	}
	if len(seeds) > 4 {
		seeds = seeds[:4]
	}
	return strings.Join(seeds, " ")
}

func marshalInline(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func jsonEqual(left, right []byte) bool {
	var leftValue any
	var rightValue any
	if err := json.Unmarshal(left, &leftValue); err != nil {
		return strings.TrimSpace(string(left)) == strings.TrimSpace(string(right))
	}
	if err := json.Unmarshal(right, &rightValue); err != nil {
		return strings.TrimSpace(string(left)) == strings.TrimSpace(string(right))
	}
	leftBytes, _ := json.Marshal(leftValue)
	rightBytes, _ := json.Marshal(rightValue)
	return string(leftBytes) == string(rightBytes)
}

func manifestPromptVersionParams() research.EnsurePromptVersionParams {
	schema := map[string]any{
		"type": "object",
		"required": []string{
			"summary",
			"key_facts",
			"risks",
			"open_questions",
			"recent_learnings",
			"next_actions",
		},
		"additionalProperties": false,
		"properties": map[string]any{
			"summary": map[string]any{"type": "string"},
			"key_facts": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
			"risks": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
			"open_questions": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
			"recent_learnings": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
			"next_actions": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
		},
	}
	schemaJSON, _ := json.Marshal(schema)
	return research.EnsurePromptVersionParams{
		Name:             "working-memory-manifest",
		Role:             "manifest",
		Version:          "v1",
		Template:         "Compose a scoped working-memory manifest from deterministic lab state.",
		OutputSchemaJSON: schemaJSON,
		Status:           "active",
	}
}
