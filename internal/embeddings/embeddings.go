package embeddings

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"strings"
)

const (
	DefaultDimensions = 1536

	TaskRetrievalDocument = "RETRIEVAL_DOCUMENT"
	TaskRetrievalQuery    = "RETRIEVAL_QUERY"
)

type Identity struct {
	Provider   string
	Model      string
	Dimensions int
	Version    string
}

func (i Identity) Validate() error {
	if strings.TrimSpace(i.Provider) == "" {
		return fmt.Errorf("embedding provider is required")
	}
	if strings.TrimSpace(i.Model) == "" {
		return fmt.Errorf("embedding model is required")
	}
	if i.Dimensions <= 0 {
		return fmt.Errorf("embedding dimensions must be positive")
	}
	if strings.TrimSpace(i.Version) == "" {
		return fmt.Errorf("embedding version is required")
	}
	return nil
}

type Provider interface {
	Identity() Identity
	Embed(context.Context, Request) (Response, error)
}

type Input struct {
	Text     string
	Title    string
	TaskType string
}

type Request struct {
	Inputs []Input
}

type Response struct {
	Embeddings [][]float32
}

func ValidateResponse(identity Identity, response Response, expectedCount int) error {
	if err := identity.Validate(); err != nil {
		return err
	}
	if len(response.Embeddings) != expectedCount {
		return fmt.Errorf("embedding response count %d does not match input count %d", len(response.Embeddings), expectedCount)
	}
	for idx, vector := range response.Embeddings {
		if len(vector) != identity.Dimensions {
			return fmt.Errorf("embedding %d has %d dimensions, want %d", idx, len(vector), identity.Dimensions)
		}
	}
	return nil
}

type MockProvider struct {
	identity Identity
}

func NewMockProvider(dimensions int) *MockProvider {
	if dimensions <= 0 {
		dimensions = DefaultDimensions
	}
	return &MockProvider{
		identity: Identity{
			Provider:   "mock",
			Model:      "fnv-token-hash",
			Dimensions: dimensions,
			Version:    "mock-hash-v1",
		},
	}
}

func (p *MockProvider) Identity() Identity {
	return p.identity
}

func (p *MockProvider) Embed(_ context.Context, req Request) (Response, error) {
	out := make([][]float32, 0, len(req.Inputs))
	for _, input := range req.Inputs {
		out = append(out, hashText(input.Text, p.identity.Dimensions))
	}
	return Response{Embeddings: out}, nil
}

var tokenPattern = regexp.MustCompile(`[a-zA-Z0-9_]+`)

func hashText(text string, dimensions int) []float32 {
	vector := make([]float32, dimensions)
	tokens := tokenPattern.FindAllString(strings.ToLower(text), -1)
	if len(tokens) == 0 {
		vector[0] = 1
		return vector
	}

	for _, token := range tokens {
		h := fnv.New64a()
		_, _ = h.Write([]byte(token))
		value := h.Sum64()
		index := int(value % uint64(dimensions))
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
