package research

import (
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

func (s *Store) WithLiveBroker(broker *live.Broker) *Store {
	s.live = broker
	return s
}

func (s *Store) publishLiveUpdate(reason string, topics []string, refs ...live.Ref) {
	if s == nil || s.live == nil {
		return
	}
	s.live.Publish(live.NewUpdate(reason, topics, refs...))
}

func workflowLiveTopics(run WorkflowRun) []string {
	topics := []string{
		live.TopicJobs,
		live.TopicControlPlane,
	}

	switch strings.TrimSpace(run.TargetKind) {
	case "experiment":
		topics = append(topics, live.TopicExperiments)
	case "thread":
		topics = append(topics, live.TopicThreads)
	case "proposal":
		topics = append(topics, live.TopicProposals)
	case "manifest":
		topics = append(topics, live.TopicManifests)
	case "discovery_task":
		topics = append(topics, live.TopicDiscovery, live.TopicResearch)
	}

	switch kind := strings.TrimSpace(run.WorkflowKind); {
	case kind == "manifest_refresh":
		topics = append(topics, live.TopicManifests)
	case kind == "review":
		topics = append(topics, live.TopicProposals, live.TopicCouncil)
	case kind == "council" || kind == "strategic_council":
		topics = append(topics, live.TopicCouncil, live.TopicAllocations)
	case kind == "architect" || kind == "architect_thread_plan":
		topics = append(topics, live.TopicProposals, live.TopicThreads)
	case kind == "discovery_sync" || kind == "web_discovery" || strings.HasPrefix(kind, "scout_") || kind == "scout":
		topics = append(topics, live.TopicDiscovery, live.TopicResearch)
	case kind == "engineer_dispatch" || kind == "engineer_sync":
		topics = append(topics, live.TopicExperiments, live.TopicArtifacts)
	case kind == "chronicler":
		topics = append(topics, live.TopicReports, live.TopicArtifacts, live.TopicThreads)
	case strings.HasPrefix(kind, "taste_"):
		topics = append(topics, live.TopicTaste)
	case strings.Contains(kind, "memory"):
		topics = append(topics, live.TopicMemory)
	}

	return live.NormalizeTopics(topics)
}

func workflowLiveRefs(run WorkflowRun) []live.Ref {
	refs := []live.Ref{{
		Kind: live.RefJob,
		ID:   run.ID,
	}}
	refs = append(refs, targetLiveRefs(run.TargetKind, run.TargetID)...)
	return live.NormalizeRefs(refs)
}

func targetLiveRefs(targetKind string, targetID *string) []live.Ref {
	if targetID == nil || strings.TrimSpace(*targetID) == "" {
		return nil
	}

	id := strings.TrimSpace(*targetID)
	switch strings.TrimSpace(targetKind) {
	case "experiment":
		return []live.Ref{{Kind: live.RefExperiment, ID: id}}
	case "thread":
		return []live.Ref{{Kind: live.RefThread, ID: id}}
	case "proposal":
		return []live.Ref{{Kind: live.RefProposal, ID: id}}
	case "manifest":
		return []live.Ref{{Kind: live.RefManifest, ID: id}}
	case "artifact":
		return []live.Ref{{Kind: live.RefArtifact, ID: id}}
	default:
		return nil
	}
}

func artifactLiveTopics(ownerKind string) []string {
	topics := []string{live.TopicArtifacts}

	switch strings.TrimSpace(ownerKind) {
	case "manifest":
		topics = append(topics, live.TopicManifests, live.TopicControlPlane)
	case "experiment", "experiment_run":
		topics = append(topics, live.TopicExperiments, live.TopicControlPlane)
	case "thread":
		topics = append(topics, live.TopicThreads)
	case "proposal":
		topics = append(topics, live.TopicProposals, live.TopicCouncil)
	case "report":
		topics = append(topics, live.TopicReports, live.TopicThreads)
	case "research_item", "source_document":
		topics = append(topics, live.TopicResearch, live.TopicDiscovery, live.TopicMemory)
	case "discovery_task", "discovery_batch":
		topics = append(topics, live.TopicDiscovery, live.TopicResearch)
	}

	return live.NormalizeTopics(topics)
}

func artifactLiveRefs(ownerKind, ownerID string) []live.Ref {
	id := strings.TrimSpace(ownerID)
	if id == "" {
		return nil
	}

	switch strings.TrimSpace(ownerKind) {
	case "manifest":
		return []live.Ref{{Kind: live.RefManifest, ID: id}}
	case "experiment":
		return []live.Ref{{Kind: live.RefExperiment, ID: id}}
	case "thread":
		return []live.Ref{{Kind: live.RefThread, ID: id}}
	case "proposal":
		return []live.Ref{{Kind: live.RefProposal, ID: id}}
	default:
		return nil
	}
}

func topicForTargetKind(targetKind string) []string {
	switch strings.TrimSpace(targetKind) {
	case "thread":
		return []string{live.TopicThreads}
	case "proposal":
		return []string{live.TopicProposals}
	case "experiment":
		return []string{live.TopicExperiments}
	case "research_item":
		return []string{live.TopicResearch}
	default:
		return nil
	}
}

func manifestLiveRefs(manifest Manifest) []live.Ref {
	refs := []live.Ref{{
		Kind: live.RefManifest,
		ID:   manifest.ID,
	}}
	if manifest.ThreadID != nil && strings.TrimSpace(*manifest.ThreadID) != "" {
		refs = append(refs, live.Ref{Kind: live.RefThread, ID: strings.TrimSpace(*manifest.ThreadID)})
	}
	if manifest.ProposalID != nil && strings.TrimSpace(*manifest.ProposalID) != "" {
		refs = append(refs, live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(*manifest.ProposalID)})
	}
	return live.NormalizeRefs(refs)
}
