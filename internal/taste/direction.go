package taste

import (
	"regexp"
	"sort"
	"strings"
)

var (
	nonAlphaNumericRE = regexp.MustCompile(`[^a-z0-9]+`)
	stopwords         = map[string]struct{}{
		"a": {}, "an": {}, "and": {}, "are": {}, "as": {}, "at": {}, "be": {}, "by": {}, "for": {}, "from": {}, "in": {}, "into": {}, "is": {}, "it": {}, "its": {}, "of": {}, "on": {}, "or": {}, "that": {}, "the": {}, "their": {}, "this": {}, "to": {}, "with": {}, "via": {}, "using": {}, "use": {}, "used": {}, "new": {}, "toward": {}, "towards": {}, "over": {}, "under": {}, "through": {}, "based": {}, "learning": {}, "model": {}, "models": {}, "paper": {}, "research": {},
	}
)

func DeriveDirection(topicShard, title, summary string, tags []string) (string, string) {
	shard := normalizeShard(topicShard)
	themes := collectThemes(tags, title, summary)
	if len(themes) == 0 {
		themes = []string{"general"}
	}
	if len(themes) > 5 {
		themes = themes[:5]
	}

	key := shard + "__" + strings.Join(themes, "_")
	summaryParts := make([]string, 0, len(themes))
	for _, theme := range themes {
		summaryParts = append(summaryParts, strings.ReplaceAll(theme, "_", " "))
	}
	return key, shardLabel(shard) + ": " + strings.Join(summaryParts, ", ")
}

func PredictedHorizonDays(finalScore, confidence float64) int {
	switch {
	case finalScore >= 85 && confidence >= 75:
		return 21
	case finalScore >= 78 && confidence >= 68:
		return 35
	case finalScore >= 70 && confidence >= 60:
		return 56
	default:
		return 84
	}
}

func normalizeShard(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return "general_ml"
	}
	value = strings.ReplaceAll(value, " ", "_")
	value = nonAlphaNumericRE.ReplaceAllString(value, "_")
	value = strings.Trim(value, "_")
	if value == "" {
		return "general_ml"
	}
	return value
}

func shardLabel(value string) string {
	parts := strings.Split(normalizeShard(value), "_")
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, " ")
}

func collectThemes(tags []string, title, summary string) []string {
	out := make([]string, 0, 5)
	seen := make(map[string]struct{}, 8)

	for _, tag := range tags {
		if theme := canonicalTheme(tag); theme != "" {
			if _, ok := seen[theme]; ok {
				continue
			}
			seen[theme] = struct{}{}
			out = append(out, theme)
			if len(out) >= 5 {
				return out
			}
		}
	}

	counts := make(map[string]int)
	for _, raw := range strings.Fields(strings.ToLower(title + " " + summary)) {
		theme := canonicalTheme(raw)
		if theme == "" {
			continue
		}
		if _, ok := seen[theme]; ok {
			continue
		}
		counts[theme]++
	}

	type scoredTheme struct {
		theme string
		count int
	}
	scored := make([]scoredTheme, 0, len(counts))
	for theme, count := range counts {
		scored = append(scored, scoredTheme{theme: theme, count: count})
	}
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].count == scored[j].count {
			return scored[i].theme < scored[j].theme
		}
		return scored[i].count > scored[j].count
	})

	for _, item := range scored {
		out = append(out, item.theme)
		if len(out) >= 5 {
			break
		}
	}

	return out
}

func canonicalTheme(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = nonAlphaNumericRE.ReplaceAllString(value, "_")
	value = strings.Trim(value, "_")
	if len(value) < 3 {
		return ""
	}
	if _, ok := stopwords[value]; ok {
		return ""
	}
	value = strings.TrimSuffix(value, "_s")
	value = strings.TrimSuffix(value, "s")
	switch value {
	case "llm":
		return "language_models"
	case "agentic":
		return "agents"
	case "multimodal":
		return "multimodal"
	case "benchmarking":
		return "benchmarks"
	}
	return value
}
