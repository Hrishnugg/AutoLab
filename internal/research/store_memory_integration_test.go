package research_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestMemoryEmbeddingIdentityRequeueAndSearchFilter(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	itemID := seedMemoryResearchItem(t, ctx, db.Store)

	current := research.MemoryEmbeddingIdentity{
		Provider:   "gemini",
		Model:      "gemini-embeddings-2",
		Dimensions: 1536,
		Version:    "text-chunk-v1",
	}

	candidates, err := db.Store.ListMemoryEmbedCandidates(ctx, research.MemoryEmbedCandidateParams{
		Limit:    10,
		Identity: current,
	})
	if err != nil {
		t.Fatalf("list initial candidates: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("expected one initial candidate, got %+v", candidates)
	}

	legacy := candidates[0]
	if err := db.Store.ReplaceMemoryChunks(ctx, legacy.SourceDocumentID, itemID, []research.MemoryChunkInput{{
		ChunkIndex:             0,
		Content:                "legacy hash chunk",
		VectorLiteral:          unitVectorLiteral(1536),
		MetadataJSON:           json.RawMessage(`{"legacy":true}`),
		EmbeddingProvider:      "legacy_hash",
		EmbeddingModel:         "fnv-token-hash",
		EmbeddingDimensions:    1536,
		EmbeddingVersion:       "legacy-hash-v1",
		SourceDocumentChecksum: legacy.Checksum,
	}}); err != nil {
		t.Fatalf("replace legacy memory chunks: %v", err)
	}

	candidates, err = db.Store.ListMemoryEmbedCandidates(ctx, research.MemoryEmbedCandidateParams{
		Limit:    10,
		Identity: current,
	})
	if err != nil {
		t.Fatalf("list candidates after legacy chunk: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("expected legacy identity to be requeued, got %+v", candidates)
	}

	if err := db.Store.ReplaceMemoryChunks(ctx, legacy.SourceDocumentID, itemID, []research.MemoryChunkInput{{
		ChunkIndex:             0,
		Content:                "current gemini chunk",
		VectorLiteral:          unitVectorLiteral(1536),
		MetadataJSON:           json.RawMessage(`{"current":true}`),
		EmbeddingProvider:      current.Provider,
		EmbeddingModel:         current.Model,
		EmbeddingDimensions:    current.Dimensions,
		EmbeddingVersion:       current.Version,
		SourceDocumentChecksum: legacy.Checksum,
	}}); err != nil {
		t.Fatalf("replace current memory chunks: %v", err)
	}

	candidates, err = db.Store.ListMemoryEmbedCandidates(ctx, research.MemoryEmbedCandidateParams{
		Limit:    10,
		Identity: current,
	})
	if err != nil {
		t.Fatalf("list candidates after current chunk: %v", err)
	}
	if len(candidates) != 0 {
		t.Fatalf("expected current identity to suppress requeue, got %+v", candidates)
	}

	hits, err := db.Store.SearchMemoryChunks(ctx, research.MemorySearchParams{
		VectorLiteral: unitVectorLiteral(1536),
		Limit:         10,
		Identity:      current,
	})
	if err != nil {
		t.Fatalf("search current chunks: %v", err)
	}
	if len(hits) != 1 || hits[0].Content != "current gemini chunk" {
		t.Fatalf("expected only current chunk, got %+v", hits)
	}
}

func seedMemoryResearchItem(t *testing.T, ctx context.Context, store *research.Store) string {
	t.Helper()

	itemID, err := store.UpsertResearchItemWithDocument(ctx,
		research.UpsertResearchItemParams{
			Kind:         "paper",
			Source:       "semantic_scholar",
			ExternalID:   "memory-test-" + strings.ReplaceAll(t.Name(), "/", "-"),
			CanonicalKey: "memory-test:" + strings.ReplaceAll(t.Name(), "/", "-"),
			Title:        "Memory Embedding Test Paper",
			Summary:      "Seeded memory embedding test paper.",
			CanonicalURL: "https://example.com/memory-test",
			Status:       "ingested",
			Domain:       "ai_ml",
			Subdomain:    "agents",
			AuthorsJSON:  json.RawMessage(`[]`),
			TagsJSON:     json.RawMessage(`["memory"]`),
			MetadataJSON: json.RawMessage(`{}`),
		},
		research.UpsertSourceDocumentParams{
			ContentType:   "full_text",
			StorageURI:    "memory://memory-test",
			Checksum:      "checksum-v1",
			TokenCount:    12,
			ExtractedText: "This source document should be embedded with Gemini.",
			MetadataJSON:  json.RawMessage(`{}`),
		},
	)
	if err != nil {
		t.Fatalf("seed memory research item: %v", err)
	}
	return itemID
}

func unitVectorLiteral(dimensions int) string {
	parts := make([]string, dimensions)
	for idx := range parts {
		if idx == 0 {
			parts[idx] = "1"
		} else {
			parts[idx] = "0"
		}
	}
	return "[" + strings.Join(parts, ",") + "]"
}
