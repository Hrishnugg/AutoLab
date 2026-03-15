package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

const embeddingDimensions = 1536

type Embedder interface {
	Run(context.Context, RunRequest) (RunResult, error)
}

type Searcher interface {
	Search(context.Context, SearchRequest) (SearchResult, error)
}

type RunRequest struct {
	Limit int `json:"limit"`
}

type RunResult struct {
	Processed         int      `json:"processed"`
	EmbeddedDocuments int      `json:"embedded_documents"`
	ChunkCount        int      `json:"chunk_count"`
	ResearchItemIDs   []string `json:"research_item_ids"`
}

type SearchRequest struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

type SearchResult struct {
	Query   string                     `json:"query"`
	Chunks  []research.MemorySearchHit `json:"chunks"`
	Reports []research.ReportSearchHit `json:"reports"`
}

type Service struct {
	research *research.Store
}

func NewService(researchStore *research.Store) *Service {
	return &Service{research: researchStore}
}

func (s *Service) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if s.research == nil {
		return RunResult{}, fmt.Errorf("memory service not configured")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 25
	}

	candidates, err := s.research.ListMemoryEmbedCandidates(ctx, limit)
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		Processed:       len(candidates),
		ResearchItemIDs: make([]string, 0, len(candidates)),
	}

	for _, candidate := range candidates {
		chunks := splitIntoChunks(strings.ToValidUTF8(candidate.ExtractedText, ""), 1600, 200)
		inputs := make([]research.MemoryChunkInput, 0, len(chunks))
		for idx, chunk := range chunks {
			metadataJSON, err := json.Marshal(map[string]any{
				"content_type":   candidate.ContentType,
				"research_title": candidate.ResearchTitle,
			})
			if err != nil {
				return RunResult{}, fmt.Errorf("marshal memory chunk metadata: %w", err)
			}
			inputs = append(inputs, research.MemoryChunkInput{
				ChunkIndex:    idx,
				Content:       strings.ToValidUTF8(chunk, ""),
				VectorLiteral: encodeVectorLiteral(embedText(candidate.ResearchTitle + "\n" + chunk)),
				MetadataJSON:  metadataJSON,
			})
		}

		if err := s.research.ReplaceMemoryChunks(ctx, candidate.SourceDocumentID, candidate.ResearchItemID, inputs); err != nil {
			return RunResult{}, err
		}

		result.EmbeddedDocuments++
		result.ChunkCount += len(inputs)
		result.ResearchItemIDs = append(result.ResearchItemIDs, candidate.ResearchItemID)
	}

	return result, nil
}

func (s *Service) Search(ctx context.Context, req SearchRequest) (SearchResult, error) {
	if s.research == nil {
		return SearchResult{}, fmt.Errorf("memory service not configured")
	}

	query := strings.TrimSpace(req.Query)
	if query == "" {
		return SearchResult{}, fmt.Errorf("query is required")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 5
	}

	vectorLiteral := encodeVectorLiteral(embedText(query))
	chunks, err := s.research.SearchMemoryChunks(ctx, vectorLiteral, limit)
	if err != nil {
		return SearchResult{}, err
	}
	reports, err := s.research.SearchReports(ctx, query, limit)
	if err != nil {
		return SearchResult{}, err
	}

	sort.SliceStable(chunks, func(i, j int) bool {
		return chunks[i].Score > chunks[j].Score
	})

	return SearchResult{
		Query:   query,
		Chunks:  chunks,
		Reports: reports,
	}, nil
}

func splitIntoChunks(text string, targetSize, overlap int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	paras := strings.Split(text, "\n\n")
	chunks := make([]string, 0)
	current := ""
	for _, para := range paras {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}

		if current == "" {
			current = para
			continue
		}

		if len(current)+2+len(para) <= targetSize {
			current += "\n\n" + para
			continue
		}

		chunks = append(chunks, current)
		if overlap > 0 && len([]rune(current)) > overlap {
			current = suffixRunes(current, overlap) + "\n\n" + para
		} else {
			current = para
		}
	}
	if current != "" {
		chunks = append(chunks, current)
	}

	return chunks
}

func suffixRunes(value string, count int) string {
	runes := []rune(value)
	if count <= 0 || len(runes) <= count {
		return value
	}
	return string(runes[len(runes)-count:])
}

var tokenPattern = regexp.MustCompile(`[a-zA-Z0-9_]+`)

func embedText(text string) []float32 {
	vector := make([]float32, embeddingDimensions)
	tokens := tokenPattern.FindAllString(strings.ToLower(text), -1)
	if len(tokens) == 0 {
		vector[0] = 1
		return vector
	}

	for _, token := range tokens {
		h := fnv.New64a()
		_, _ = h.Write([]byte(token))
		value := h.Sum64()
		index := int(value % embeddingDimensions)
		sign := float32(1)
		if (value>>8)&1 == 1 {
			sign = -1
		}
		vector[index] += sign
	}

	var norm float64
	for _, value := range vector {
		norm += float64(value * value)
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		vector[0] = 1
		return vector
	}

	for idx, value := range vector {
		vector[idx] = float32(float64(value) / norm)
	}

	return vector
}

func encodeVectorLiteral(vector []float32) string {
	parts := make([]string, len(vector))
	for idx, value := range vector {
		parts[idx] = fmt.Sprintf("%.6f", value)
	}
	return "[" + strings.Join(parts, ",") + "]"
}
