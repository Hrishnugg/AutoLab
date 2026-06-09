package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/embeddings"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

const embeddingDimensions = embeddings.DefaultDimensions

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
	research   *research.Store
	vectorizer embeddings.Provider
}

func NewService(researchStore *research.Store, vectorizer embeddings.Provider) *Service {
	return &Service{research: researchStore, vectorizer: vectorizer}
}

func (s *Service) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if s.research == nil {
		return RunResult{}, fmt.Errorf("memory service not configured")
	}
	identity, err := s.embeddingIdentity()
	if err != nil {
		return RunResult{}, err
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 25
	}

	candidates, err := s.research.ListMemoryEmbedCandidates(ctx, research.MemoryEmbedCandidateParams{
		Limit:    limit,
		Identity: toResearchEmbeddingIdentity(identity),
	})
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		Processed:       len(candidates),
		ResearchItemIDs: make([]string, 0, len(candidates)),
	}

	for _, candidate := range candidates {
		chunks := splitIntoChunks(strings.ToValidUTF8(candidate.ExtractedText, ""), 1600, 200)
		if len(chunks) == 0 {
			continue
		}

		embeddingInputs := make([]embeddings.Input, 0, len(chunks))
		for _, chunk := range chunks {
			embeddingInputs = append(embeddingInputs, embeddings.Input{
				Text:     candidate.ResearchTitle + "\n" + chunk,
				Title:    candidate.ResearchTitle,
				TaskType: embeddings.TaskRetrievalDocument,
			})
		}
		embedResult, err := s.vectorizer.Embed(ctx, embeddings.Request{Inputs: embeddingInputs})
		if err != nil {
			return RunResult{}, fmt.Errorf("embed source document %s: %w", candidate.SourceDocumentID, err)
		}
		if err := embeddings.ValidateResponse(identity, embedResult, len(chunks)); err != nil {
			return RunResult{}, fmt.Errorf("validate source document %s embeddings: %w", candidate.SourceDocumentID, err)
		}

		inputs := make([]research.MemoryChunkInput, 0, len(chunks))
		for idx, chunk := range chunks {
			metadataJSON, err := json.Marshal(map[string]any{
				"content_type":             candidate.ContentType,
				"research_title":           candidate.ResearchTitle,
				"embedding_provider":       identity.Provider,
				"embedding_model":          identity.Model,
				"embedding_dimensions":     identity.Dimensions,
				"embedding_version":        identity.Version,
				"source_document_checksum": candidate.Checksum,
			})
			if err != nil {
				return RunResult{}, fmt.Errorf("marshal memory chunk metadata: %w", err)
			}
			inputs = append(inputs, research.MemoryChunkInput{
				ChunkIndex:             idx,
				Content:                strings.ToValidUTF8(chunk, ""),
				VectorLiteral:          encodeVectorLiteral(embedResult.Embeddings[idx]),
				MetadataJSON:           metadataJSON,
				EmbeddingProvider:      identity.Provider,
				EmbeddingModel:         identity.Model,
				EmbeddingDimensions:    identity.Dimensions,
				EmbeddingVersion:       identity.Version,
				SourceDocumentChecksum: candidate.Checksum,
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
	identity, err := s.embeddingIdentity()
	if err != nil {
		return SearchResult{}, err
	}

	query := strings.TrimSpace(req.Query)
	if query == "" {
		return SearchResult{}, fmt.Errorf("query is required")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 5
	}

	embedResult, err := s.vectorizer.Embed(ctx, embeddings.Request{
		Inputs: []embeddings.Input{{
			Text:     query,
			TaskType: embeddings.TaskRetrievalQuery,
		}},
	})
	if err != nil {
		return SearchResult{}, fmt.Errorf("embed memory query: %w", err)
	}
	if err := embeddings.ValidateResponse(identity, embedResult, 1); err != nil {
		return SearchResult{}, fmt.Errorf("validate query embedding: %w", err)
	}

	vectorLiteral := encodeVectorLiteral(embedResult.Embeddings[0])
	chunks, err := s.research.SearchMemoryChunks(ctx, research.MemorySearchParams{
		VectorLiteral: vectorLiteral,
		Limit:         limit,
		Identity:      toResearchEmbeddingIdentity(identity),
	})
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

func (s *Service) embeddingIdentity() (embeddings.Identity, error) {
	if s.vectorizer == nil {
		return embeddings.Identity{}, fmt.Errorf("memory embedding provider not configured")
	}
	identity := s.vectorizer.Identity()
	identity.Provider = strings.TrimSpace(identity.Provider)
	identity.Model = strings.TrimSpace(identity.Model)
	identity.Version = strings.TrimSpace(identity.Version)
	if err := identity.Validate(); err != nil {
		return embeddings.Identity{}, err
	}
	return identity, nil
}

func toResearchEmbeddingIdentity(identity embeddings.Identity) research.MemoryEmbeddingIdentity {
	return research.MemoryEmbeddingIdentity{
		Provider:   identity.Provider,
		Model:      identity.Model,
		Dimensions: identity.Dimensions,
		Version:    identity.Version,
	}
}

func encodeVectorLiteral(vector []float32) string {
	parts := make([]string, len(vector))
	for idx, value := range vector {
		parts[idx] = fmt.Sprintf("%.6f", value)
	}
	return "[" + strings.Join(parts, ",") + "]"
}
