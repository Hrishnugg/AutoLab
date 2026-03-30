package discoverymesh

import (
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

func shouldSpawnCorroboration(candidate research.ScoutCandidate, evidence []scout.ObservationEvidence, config Config) (bool, bool) {
	corroborate := false
	hydrate := false
	for _, item := range evidence {
		if item.FinalScore < config.CorroborateScoreThreshold || item.Confidence < config.CorroborateConfidenceThreshold {
			continue
		}
		switch strings.TrimSpace(candidate.Kind) {
		case "paper":
			if item.Recommendation == "propose" || item.Recommendation == "hydrate" {
				corroborate = true
				if !candidate.HasPDFArtifact && !candidate.HasFullText {
					hydrate = true
				}
			}
		case "repo", "model":
			if item.Recommendation == "propose" {
				corroborate = true
			}
		}
	}
	return corroborate, hydrate
}

func corroborationSourcesForCandidate(sourceName string, kind string) []string {
	switch strings.TrimSpace(kind) {
	case "repo":
		return orderedUniqueNonEmpty([]string{"websearch"})
	case "model":
		return orderedUniqueNonEmpty([]string{"github", "websearch"})
	default:
		switch strings.TrimSpace(sourceName) {
		case "openalex":
			return []string{"semanticscholar", "websearch"}
		case "semanticscholar":
			return []string{"openalex", "websearch"}
		default:
			return orderedUniqueNonEmpty([]string{"openalex", "semanticscholar", "websearch"})
		}
	}
}

func corroborationRequestForSource(sourceName string, candidate research.ScoutCandidate, topicShard string, maxResults int) discoverysources.DiscoverRequest {
	request := discoverysources.DiscoverRequest{
		Query:      corroborationQueryForSource(sourceName, candidate),
		TopicShard: strings.TrimSpace(topicShard),
		MaxResults: maxResults,
	}
	if strings.TrimSpace(sourceName) == "websearch" {
		request.RunMode = "interactive_web"
		request.DisableDefaultSince = true
		request.MaxPages = 2
	}
	return request
}

func corroborationQueryForSource(sourceName string, candidate research.ScoutCandidate) string {
	base := strings.TrimSpace(candidate.Title)
	switch strings.TrimSpace(sourceName) {
	case "github":
		return strings.TrimSpace(base + " inference repo implementation benchmark")
	case "semanticscholar":
		return strings.TrimSpace(base + " research paper benchmark citation")
	case "websearch":
		switch strings.TrimSpace(candidate.Kind) {
		case "repo":
			return strings.TrimSpace(base + " release benchmark repository")
		case "model":
			return strings.TrimSpace(base + " model release benchmark")
		default:
			return strings.TrimSpace(base + " paper implementation benchmark")
		}
	default:
		return base
	}
}
