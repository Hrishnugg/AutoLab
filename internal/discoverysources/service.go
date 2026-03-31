package discoverysources

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type SyncResult struct {
	Source          string   `json:"source"`
	TopicShard      string   `json:"topic_shard,omitempty"`
	RunMode         string   `json:"run_mode,omitempty"`
	Query           string   `json:"query,omitempty"`
	Fetched         int      `json:"fetched"`
	Persisted       int      `json:"persisted"`
	Failed          int      `json:"failed"`
	ResearchItemIDs []string `json:"research_item_ids"`
	Errors          []string `json:"errors,omitempty"`
}

type DefaultSyncer interface {
	SyncDefaults(context.Context) ([]SyncResult, error)
	SyncWebDefaults(context.Context) ([]SyncResult, error)
	SyncSource(context.Context, string, DiscoverRequest) (SyncResult, error)
}

type Service struct {
	logger          *slog.Logger
	researchStore   *research.Store
	sources         map[string]Source
	defaultRequests map[string]DiscoverRequest
	defaultKind     string
	defaultDomain   string
	topicShards     []TopicShard
}

type TopicShard struct {
	Key          string
	Query        string
	SourceFilter map[string]bool
}

func NewService(logger *slog.Logger, researchStore *research.Store, defaultKind string, defaultDomain string, topicShards []string, defaultRequests map[string]DiscoverRequest, sources ...Source) *Service {
	registered := make(map[string]Source, len(sources))
	for _, source := range sources {
		if source == nil {
			continue
		}
		registered[source.Name()] = source
	}

	if defaultKind == "" {
		defaultKind = "paper"
	}
	if defaultDomain == "" {
		defaultDomain = "ai_ml"
	}

	return &Service{
		logger:          logger,
		researchStore:   researchStore,
		sources:         registered,
		defaultRequests: defaultRequests,
		defaultKind:     defaultKind,
		defaultDomain:   defaultDomain,
		topicShards:     buildTopicShards(topicShards),
	}
}

func (s *Service) SyncDefaults(ctx context.Context) ([]SyncResult, error) {
	if s == nil {
		return nil, fmt.Errorf("discovery source service not configured")
	}
	return s.syncByMode(ctx, "api")
}

func (s *Service) SyncWebDefaults(ctx context.Context) ([]SyncResult, error) {
	if s == nil {
		return nil, fmt.Errorf("discovery source service not configured")
	}
	return s.syncByMode(ctx, "interactive_web")
}

func (s *Service) SyncSource(ctx context.Context, sourceName string, request DiscoverRequest) (SyncResult, error) {
	if s == nil {
		return SyncResult{}, fmt.Errorf("discovery source service not configured")
	}
	if s.researchStore == nil {
		return SyncResult{}, fmt.Errorf("discovery source service not configured")
	}

	tasks, source, err := s.planTasks(sourceName, request)
	if err != nil {
		return SyncResult{}, err
	}
	if len(tasks) == 0 {
		return SyncResult{}, fmt.Errorf("no discovery tasks planned")
	}

	results := make([]SyncResult, 0, len(tasks))
	for _, task := range tasks {
		result, err := s.syncTask(ctx, source, task)
		if err != nil {
			results = append(results, SyncResult{
				Source:     source.Name(),
				TopicShard: task.TopicShard,
				RunMode:    task.RunMode,
				Query:      task.Query,
				Failed:     1,
				Errors:     []string{err.Error()},
			})
			continue
		}
		results = append(results, result)
	}
	return aggregateSyncResults(source.Name(), results), nil
}

func (s *Service) PlanTasks(sourceName string, request DiscoverRequest) ([]DiscoveryTask, error) {
	if s == nil {
		return nil, fmt.Errorf("discovery source service not configured")
	}
	tasks, _, err := s.planTasks(sourceName, request)
	return tasks, err
}

func (s *Service) PlanDefaultTasks(runMode string, overrides DiscoverRequest) ([]DiscoveryTask, error) {
	if s == nil {
		return nil, fmt.Errorf("discovery source service not configured")
	}
	runMode = normalizedRunMode(runMode)
	sourceNames := make([]string, 0, len(s.defaultRequests))
	for sourceName, request := range s.defaultRequests {
		if normalizedRunMode(request.RunMode) != runMode {
			continue
		}
		sourceNames = append(sourceNames, sourceName)
	}
	sort.Strings(sourceNames)

	out := make([]DiscoveryTask, 0, len(sourceNames)*maxInt(len(s.topicShards), 1))
	for _, sourceName := range sourceNames {
		request := s.defaultRequests[sourceName]
		if strings.TrimSpace(overrides.TopicShard) != "" {
			request.TopicShard = strings.TrimSpace(overrides.TopicShard)
		}
		if strings.TrimSpace(overrides.Query) != "" {
			request.Query = strings.TrimSpace(overrides.Query)
		}
		if overrides.MaxResults > 0 {
			request.MaxResults = overrides.MaxResults
		}
		if overrides.Since != nil {
			request.Since = overrides.Since
		}
		if overrides.Until != nil {
			request.Until = overrides.Until
		}
		if strings.TrimSpace(overrides.AuthProfile) != "" {
			request.AuthProfile = strings.TrimSpace(overrides.AuthProfile)
		}
		if strings.TrimSpace(overrides.AllowlistProfile) != "" {
			request.AllowlistProfile = strings.TrimSpace(overrides.AllowlistProfile)
		}
		if strings.TrimSpace(overrides.SearchEngine) != "" {
			request.SearchEngine = strings.TrimSpace(overrides.SearchEngine)
		}
		if overrides.MaxPages > 0 {
			request.MaxPages = overrides.MaxPages
		}
		tasks, _, err := s.planTasks(sourceName, request)
		if err != nil {
			return nil, err
		}
		out = append(out, tasks...)
	}
	return out, nil
}

func (s *Service) EnabledSources() []string {
	if s == nil {
		return nil
	}
	out := make([]string, 0, len(s.sources))
	for sourceName := range s.sources {
		out = append(out, sourceName)
	}
	sort.Strings(out)
	return out
}

func (s *Service) HasSource(sourceName string) bool {
	if s == nil {
		return false
	}
	_, ok := s.sources[strings.TrimSpace(sourceName)]
	return ok
}

func (s *Service) AllowsSource(sourceName string, topicShard string) bool {
	if s == nil {
		return false
	}
	sourceName = strings.TrimSpace(sourceName)
	if sourceName == "" {
		return false
	}
	if _, ok := s.sources[sourceName]; !ok {
		return false
	}
	topicShard = strings.TrimSpace(topicShard)
	if topicShard == "" {
		return true
	}
	for _, shard := range s.topicShards {
		if shard.Key != topicShard {
			continue
		}
		if len(shard.SourceFilter) == 0 {
			return true
		}
		return shard.SourceFilter[sourceName]
	}
	return true
}

func (s *Service) planTasks(sourceName string, request DiscoverRequest) ([]DiscoveryTask, Source, error) {
	if s == nil {
		return nil, nil, fmt.Errorf("discovery source service not configured")
	}
	sourceName = strings.TrimSpace(sourceName)
	source, ok := s.sources[sourceName]
	if !ok {
		return nil, nil, fmt.Errorf("unknown discovery source %q", sourceName)
	}
	if request.Since == nil && !request.DisableDefaultSince {
		defaultSince := time.Now().Add(-14 * 24 * time.Hour).UTC()
		request.Since = &defaultSince
	}

	tasks := []DiscoveryTask{s.discoveryTask(sourceName, request)}
	if strings.TrimSpace(request.TopicShard) == "" {
		tasks = s.defaultTasksForSource(sourceName, request)
	}
	return tasks, source, nil
}

func (s *Service) syncByMode(ctx context.Context, runMode string) ([]SyncResult, error) {
	if s == nil {
		return nil, fmt.Errorf("discovery source service not configured")
	}
	if s.researchStore == nil {
		return nil, fmt.Errorf("discovery source service not configured")
	}

	sourceNames := make([]string, 0, len(s.defaultRequests))
	for sourceName, request := range s.defaultRequests {
		if normalizedRunMode(request.RunMode) != normalizedRunMode(runMode) {
			continue
		}
		sourceNames = append(sourceNames, sourceName)
	}
	sort.Strings(sourceNames)

	type taskResult struct {
		result SyncResult
	}
	results := make([]SyncResult, 0)
	outCh := make(chan taskResult, len(sourceNames)*maxInt(len(s.topicShards), 1))
	var wg sync.WaitGroup
	for _, sourceName := range sourceNames {
		source, ok := s.sources[sourceName]
		if !ok {
			continue
		}
		for _, task := range s.defaultTasksForSource(sourceName, s.defaultRequests[sourceName]) {
			source := source
			task := task
			wg.Add(1)
			go func() {
				defer wg.Done()
				result, err := s.syncTask(ctx, source, task)
				if err != nil {
					outCh <- taskResult{result: SyncResult{
						Source:     source.Name(),
						TopicShard: task.TopicShard,
						RunMode:    task.RunMode,
						Query:      task.Query,
						Failed:     1,
						Errors:     []string{err.Error()},
					}}
					return
				}
				outCh <- taskResult{result: result}
			}()
		}
	}
	wg.Wait()
	close(outCh)
	for out := range outCh {
		results = append(results, out.result)
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Source == results[j].Source {
			return results[i].TopicShard < results[j].TopicShard
		}
		return results[i].Source < results[j].Source
	})
	return results, nil
}

func (s *Service) syncTask(ctx context.Context, source Source, task DiscoveryTask) (SyncResult, error) {
	if s == nil {
		return SyncResult{}, fmt.Errorf("discovery source service not configured")
	}
	if task.Since == nil && normalizedRunMode(task.RunMode) == "api" {
		defaultSince := time.Now().Add(-14 * 24 * time.Hour).UTC()
		task.Since = &defaultSince
	}
	request := DiscoverRequest{
		Query:               task.Query,
		Source:              task.Source,
		TopicShard:          task.TopicShard,
		RunMode:             task.RunMode,
		AuthProfile:         task.AuthProfile,
		AllowlistProfile:    task.AllowlistProfile,
		SearchEngine:        task.SearchEngine,
		MaxPages:            task.MaxPages,
		MaxResults:          task.MaxResults,
		Since:               task.Since,
		DisableDefaultSince: task.Since == nil,
	}

	discovered, err := source.Discover(ctx, request)
	if err != nil {
		return SyncResult{}, fmt.Errorf("discover from %s: %w", source.Name(), err)
	}

	result := SyncResult{
		Source:          source.Name(),
		TopicShard:      task.TopicShard,
		RunMode:         task.RunMode,
		Query:           task.Query,
		Fetched:         len(discovered.Items),
		ResearchItemIDs: make([]string, 0, len(discovered.Items)),
	}
	for _, item := range discovered.Items {
		itemParams, docParams, err := BuildResearchParams(item, s.defaultKind, s.defaultDomain)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, err.Error())
			continue
		}
		observationParams, err := BuildObservationParams(item, request)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, err.Error())
			continue
		}
		researchItemID, err := s.researchStore.UpsertObservedResearchItemWithDocument(ctx, itemParams, docParams, observationParams)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, err.Error())
			if s.logger != nil {
				s.logger.Error("failed to persist discovered item", "source", source.Name(), "external_id", item.ExternalID, "topic_shard", task.TopicShard, "error", err)
			}
			continue
		}
		result.Persisted++
		result.ResearchItemIDs = append(result.ResearchItemIDs, researchItemID)
	}

	if err := s.insertDiscoveryEntry(ctx, result, request); err != nil && s.logger != nil {
		s.logger.Error("failed to insert discovery source summary", "source", source.Name(), "error", err)
	}

	return result, nil
}

func (s *Service) insertDiscoveryEntry(ctx context.Context, result SyncResult, request DiscoverRequest) error {
	if s.researchStore == nil {
		return nil
	}

	payloadJSON, err := json.Marshal(map[string]any{
		"source":             result.Source,
		"query":              strings.TrimSpace(request.Query),
		"topic_shard":        strings.TrimSpace(request.TopicShard),
		"run_mode":           normalizedRunMode(request.RunMode),
		"topics":             request.Topics,
		"fetched":            result.Fetched,
		"persisted":          result.Persisted,
		"failed":             result.Failed,
		"research_item_ids":  result.ResearchItemIDs,
		"errors":             result.Errors,
		"source_summary_uri": fmt.Sprintf("source://%s", result.Source),
	})
	if err != nil {
		return fmt.Errorf("marshal discovery source payload: %w", err)
	}

	title := fmt.Sprintf("Discovery sync: %s persisted %d of %d items", result.Source, result.Persisted, result.Fetched)
	body := fmt.Sprintf(
		"Source %s completed with query %q. Persisted %d items, %d failed.",
		result.Source,
		strings.TrimSpace(request.Query),
		result.Persisted,
		result.Failed,
	)
	if len(result.Errors) > 0 {
		body += " Errors: " + strings.Join(result.Errors, "; ")
	}

	return s.researchStore.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		SourceWorkflow: "scout",
		EntryType:      "insight",
		Title:          title,
		Body:           body,
		PayloadJSON:    payloadJSON,
	})
}

func (s *Service) defaultTasksForSource(sourceName string, request DiscoverRequest) []DiscoveryTask {
	if strings.TrimSpace(request.TopicShard) != "" {
		return []DiscoveryTask{s.discoveryTask(sourceName, request)}
	}

	runMode := normalizedRunMode(request.RunMode)
	if len(s.topicShards) == 0 || runMode == "interactive_web" && isInteractiveWebSource(sourceName) && len(s.topicShards) == 0 {
		return []DiscoveryTask{s.discoveryTask(sourceName, request)}
	}

	out := make([]DiscoveryTask, 0, len(s.topicShards))
	for _, shard := range s.topicShards {
		if len(shard.SourceFilter) > 0 && !shard.SourceFilter[sourceName] {
			continue
		}
		shardRequest := request
		shardRequest.TopicShard = shard.Key
		shardRequest.Query = buildTaskQuery(request.Query, shard.Query)
		out = append(out, s.discoveryTask(sourceName, shardRequest))
	}
	if len(out) == 0 {
		return []DiscoveryTask{s.discoveryTask(sourceName, request)}
	}
	return out
}

func (s *Service) discoveryTask(sourceName string, request DiscoverRequest) DiscoveryTask {
	return DiscoveryTask{
		Source:           sourceName,
		TopicShard:       strings.TrimSpace(request.TopicShard),
		Query:            strings.TrimSpace(request.Query),
		MaxResults:       request.MaxResults,
		Since:            request.Since,
		RunMode:          normalizedRunMode(request.RunMode),
		AuthProfile:      strings.TrimSpace(request.AuthProfile),
		AllowlistProfile: strings.TrimSpace(request.AllowlistProfile),
		SearchEngine:     strings.TrimSpace(request.SearchEngine),
		MaxPages:         request.MaxPages,
	}
}

func buildTaskQuery(baseQuery string, shardQuery string) string {
	baseQuery = strings.TrimSpace(baseQuery)
	shardQuery = strings.TrimSpace(shardQuery)
	switch {
	case baseQuery == "":
		return shardQuery
	case shardQuery == "":
		return baseQuery
	default:
		return baseQuery + " " + shardQuery
	}
}

func normalizedRunMode(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "interactive_web") {
		return "interactive_web"
	}
	return "api"
}

func maxInt(values ...int) int {
	best := 0
	for _, value := range values {
		if value > best {
			best = value
		}
	}
	return best
}

func buildTopicShards(keys []string) []TopicShard {
	if len(keys) == 0 {
		keys = []string{"agents", "foundation_models", "multimodal", "ml_systems", "open_source_repos", "model_releases"}
	}

	definitions := map[string]TopicShard{
		"agents":            {Key: "agents", Query: "agents autonomous reasoning tool use", SourceFilter: map[string]bool{"arxiv": true, "openalex": true, "semanticscholar": true, "paperswithcode": true, "github": true, "huggingface": true, "websearch": true, "releasefeeds": true, "socialnews": true}},
		"foundation_models": {Key: "foundation_models", Query: "foundation models llm transformer alignment", SourceFilter: map[string]bool{"arxiv": true, "openalex": true, "semanticscholar": true, "paperswithcode": true, "github": true, "huggingface": true, "websearch": true, "releasefeeds": true, "socialnews": true}},
		"multimodal":        {Key: "multimodal", Query: "multimodal vision audio video", SourceFilter: map[string]bool{"arxiv": true, "openalex": true, "semanticscholar": true, "paperswithcode": true, "github": true, "huggingface": true, "websearch": true, "releasefeeds": true, "socialnews": true}},
		"ml_systems":        {Key: "ml_systems", Query: "ml systems inference serving optimization", SourceFilter: map[string]bool{"arxiv": true, "openalex": true, "semanticscholar": true, "paperswithcode": true, "github": true, "websearch": true, "releasefeeds": true, "socialnews": true}},
		"open_source_repos": {Key: "open_source_repos", Query: "open source ai repositories releases frameworks", SourceFilter: map[string]bool{"github": true, "websearch": true, "releasefeeds": true, "socialnews": true}},
		"model_releases":    {Key: "model_releases", Query: "model releases checkpoints benchmarks", SourceFilter: map[string]bool{"huggingface": true, "websearch": true, "github": true, "openalex": true, "semanticscholar": true, "paperswithcode": true, "releasefeeds": true, "socialnews": true}},
	}

	out := make([]TopicShard, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if shard, ok := definitions[key]; ok {
			out = append(out, shard)
			seen[key] = struct{}{}
			continue
		}
		out = append(out, TopicShard{Key: key, Query: key})
		seen[key] = struct{}{}
	}
	return out
}

func aggregateSyncResults(source string, results []SyncResult) SyncResult {
	aggregated := SyncResult{
		Source:          source,
		ResearchItemIDs: make([]string, 0),
		Errors:          make([]string, 0),
	}
	for _, result := range results {
		aggregated.Fetched += result.Fetched
		aggregated.Persisted += result.Persisted
		aggregated.Failed += result.Failed
		aggregated.ResearchItemIDs = append(aggregated.ResearchItemIDs, result.ResearchItemIDs...)
		aggregated.Errors = append(aggregated.Errors, result.Errors...)
	}
	return aggregated
}

func isInteractiveWebSource(sourceName string) bool {
	switch strings.TrimSpace(strings.ToLower(sourceName)) {
	case "websearch", "socialnews":
		return true
	default:
		return false
	}
}
