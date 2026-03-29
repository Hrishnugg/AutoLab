package fulltext

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	pdf "github.com/ledongthuc/pdf"

	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
)

type Hydrator interface {
	HydrateResearchItem(context.Context, string) (HydrationResult, error)
}

type HydrationResult struct {
	ResearchItemID string `json:"research_item_id"`
	Title          string `json:"title"`
	PDFURL         string `json:"pdf_url"`
	PDFStorageURI  string `json:"pdf_storage_uri"`
	BytesFetched   int    `json:"bytes_fetched"`
	TextCharacters int    `json:"text_characters"`
	TokenEstimate  int    `json:"token_estimate"`
}

type Service struct {
	logger     *slog.Logger
	research   *research.Store
	storage    *storage.LocalStore
	httpClient *http.Client
	maxBytes   int64
	refresher  manifests.RefreshScheduler
}

func NewService(
	logger *slog.Logger,
	researchStore *research.Store,
	artifactStore *storage.LocalStore,
	timeout time.Duration,
	maxBytes int64,
) *Service {
	return &Service{
		logger:   logger,
		research: researchStore,
		storage:  artifactStore,
		httpClient: &http.Client{
			Timeout: timeout,
		},
		maxBytes: maxBytes,
	}
}

func (s *Service) WithManifestRefresher(refresher manifests.RefreshScheduler) *Service {
	s.refresher = refresher
	return s
}

func (s *Service) HydrateResearchItem(ctx context.Context, researchItemID string) (HydrationResult, error) {
	if s.research == nil {
		return HydrationResult{}, fmt.Errorf("fulltext service not configured")
	}

	item, err := s.research.GetResearchItem(ctx, researchItemID)
	if err != nil {
		return HydrationResult{}, err
	}

	pdfURL, err := extractPDFURL(item)
	if err != nil {
		return HydrationResult{}, err
	}

	pdfBytes, err := s.downloadPDF(ctx, pdfURL)
	if err != nil {
		return HydrationResult{}, err
	}

	pdfChecksum := sha256.Sum256(pdfBytes)
	pdfChecksumHex := hex.EncodeToString(pdfChecksum[:])
	pdfStorageURI := ""
	if s.storage != nil {
		pdfStorageURI, err = s.storage.Save(ctx, fmt.Sprintf("research_items/%s/source.pdf", item.ID), pdfBytes)
		if err != nil {
			return HydrationResult{}, fmt.Errorf("persist raw pdf artifact: %w", err)
		}
	}

	pdfMetadataJSON, err := json.Marshal(map[string]any{
		"source":        "arxiv_pdf",
		"pdf_url":       pdfURL,
		"downloaded_at": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return HydrationResult{}, fmt.Errorf("marshal pdf artifact metadata: %w", err)
	}

	if pdfStorageURI != "" {
		if err := s.research.UpsertArtifact(ctx, research.UpsertArtifactParams{
			OwnerKind:    "research_item",
			OwnerID:      item.ID,
			ArtifactKind: "source_pdf",
			StorageURI:   pdfStorageURI,
			ContentType:  "application/pdf",
			Checksum:     pdfChecksumHex,
			SizeBytes:    int64(len(pdfBytes)),
			MetadataJSON: pdfMetadataJSON,
		}); err != nil {
			return HydrationResult{}, err
		}
	}

	text, err := extractPDFText(pdfBytes)
	if err != nil {
		return HydrationResult{}, err
	}

	text = normalizeExtractedText(text)
	if text == "" {
		return HydrationResult{}, fmt.Errorf("pdf text extraction returned empty content")
	}

	checksum := sha256.Sum256([]byte(text))
	checksumHex := hex.EncodeToString(checksum[:])

	metadataJSON, err := json.Marshal(map[string]any{
		"source":          "pdf",
		"pdf_url":         pdfURL,
		"extracted_at":    time.Now().UTC().Format(time.RFC3339),
		"bytes":           len(pdfBytes),
		"pdf_checksum":    pdfChecksumHex,
		"pdf_storage_uri": pdfStorageURI,
	})
	if err != nil {
		return HydrationResult{}, fmt.Errorf("marshal fulltext metadata: %w", err)
	}

	if err := s.research.UpsertSourceDocument(ctx, item.ID, research.UpsertSourceDocumentParams{
		ContentType:   "full_text",
		StorageURI:    fmt.Sprintf("inline://research_items/%s/full_text/%s", item.ID, checksumHex),
		Checksum:      checksumHex,
		TokenCount:    estimateTokenCount(text),
		ExtractedText: text,
		MetadataJSON:  metadataJSON,
	}); err != nil {
		return HydrationResult{}, err
	}

	s.logger.Info("hydrated research item full text", "research_item_id", item.ID, "pdf_url", pdfURL, "chars", len(text))
	if s.refresher != nil {
		if err := s.refresher.ScheduleForResearchItem(ctx, item.ID, "full_text_hydrated_for_linked_source"); err != nil {
			return HydrationResult{}, fmt.Errorf("schedule manifest refresh from fulltext hydration: %w", err)
		}
	}

	return HydrationResult{
		ResearchItemID: item.ID,
		Title:          item.Title,
		PDFURL:         pdfURL,
		PDFStorageURI:  pdfStorageURI,
		BytesFetched:   len(pdfBytes),
		TextCharacters: len(text),
		TokenEstimate:  estimateTokenCount(text),
	}, nil
}

func (s *Service) downloadPDF(ctx context.Context, pdfURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pdfURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build pdf request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download pdf: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected pdf status code: %d", resp.StatusCode)
	}

	limited := io.LimitReader(resp.Body, s.maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read pdf body: %w", err)
	}
	if int64(len(data)) > s.maxBytes {
		return nil, fmt.Errorf("pdf exceeds max size limit of %d bytes", s.maxBytes)
	}

	return data, nil
}

func extractPDFText(data []byte) (string, error) {
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("open pdf: %w", err)
	}

	pages := make([]string, 0, reader.NumPage())
	for pageNum := 1; pageNum <= reader.NumPage(); pageNum++ {
		page := reader.Page(pageNum)
		if page.V.IsNull() {
			continue
		}

		pageText := reconstructPageText(page.Content().Text)
		if strings.TrimSpace(pageText) != "" {
			pages = append(pages, pageText)
		}
	}
	if len(pages) == 0 {
		return "", fmt.Errorf("extract pdf text: no readable page text found")
	}

	return strings.Join(pages, "\n\n"), nil
}

func extractPDFURL(item research.ResearchItem) (string, error) {
	var metadata struct {
		PDFURL string `json:"pdf_url"`
	}
	if len(item.MetadataJSON) > 0 {
		if err := json.Unmarshal(item.MetadataJSON, &metadata); err != nil {
			return "", fmt.Errorf("parse research item metadata: %w", err)
		}
	}

	if strings.TrimSpace(metadata.PDFURL) != "" {
		return strings.TrimSpace(metadata.PDFURL), nil
	}

	if item.Source == "arxiv" && strings.TrimSpace(item.ExternalID) != "" {
		return fmt.Sprintf("https://arxiv.org/pdf/%s", item.ExternalID), nil
	}

	return "", fmt.Errorf("no pdf url available for research item %s", item.ID)
}

func normalizeExtractedText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	blankCount := 0

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			blankCount++
			if blankCount <= 2 {
				out = append(out, "")
			}
			continue
		}

		blankCount = 0
		out = append(out, line)
	}

	return strings.TrimSpace(strings.Join(out, "\n"))
}

func reconstructPageText(items []pdf.Text) string {
	if len(items) == 0 {
		return ""
	}

	sort.SliceStable(items, func(i, j int) bool {
		if math.Abs(items[i].Y-items[j].Y) > 1.5 {
			return items[i].Y > items[j].Y
		}
		return items[i].X < items[j].X
	})

	lines := make([][]pdf.Text, 0)
	currentLine := []pdf.Text{items[0]}
	currentY := items[0].Y

	for _, item := range items[1:] {
		tolerance := math.Max(2.0, item.FontSize*0.6)
		if math.Abs(item.Y-currentY) <= tolerance {
			currentLine = append(currentLine, item)
			currentY = (currentY + item.Y) / 2
			continue
		}

		lines = append(lines, currentLine)
		currentLine = []pdf.Text{item}
		currentY = item.Y
	}
	lines = append(lines, currentLine)

	var builder strings.Builder
	var previousLineY float64
	for idx, line := range lines {
		sort.SliceStable(line, func(i, j int) bool {
			return line[i].X < line[j].X
		})

		if idx > 0 {
			lineGap := previousLineY - averageY(line)
			if lineGap > averageFontSize(line)*1.8 {
				builder.WriteString("\n\n")
			} else {
				builder.WriteByte('\n')
			}
		}

		builder.WriteString(reconstructLineText(line))
		previousLineY = averageY(line)
	}

	return builder.String()
}

func reconstructLineText(line []pdf.Text) string {
	if len(line) == 0 {
		return ""
	}

	var builder strings.Builder
	var prev pdf.Text
	for idx, item := range line {
		chunk := strings.TrimSpace(item.S)
		if chunk == "" {
			continue
		}

		if idx > 0 && shouldInsertSpace(prev, item) {
			builder.WriteByte(' ')
		}
		builder.WriteString(chunk)
		prev = item
	}

	return builder.String()
}

func shouldInsertSpace(prev, current pdf.Text) bool {
	prevText := strings.TrimSpace(prev.S)
	currentText := strings.TrimSpace(current.S)
	if prevText == "" || currentText == "" {
		return false
	}
	if strings.HasSuffix(prevText, "-") {
		return false
	}
	if strings.HasPrefix(currentText, ",") || strings.HasPrefix(currentText, ".") ||
		strings.HasPrefix(currentText, ";") || strings.HasPrefix(currentText, ":") ||
		strings.HasPrefix(currentText, ")") || strings.HasPrefix(currentText, "]") {
		return false
	}

	gap := current.X - (prev.X + prev.W)
	threshold := math.Max(1.5, math.Min(prev.FontSize, current.FontSize)*0.18)
	return gap > threshold
}

func averageY(line []pdf.Text) float64 {
	if len(line) == 0 {
		return 0
	}

	var sum float64
	for _, item := range line {
		sum += item.Y
	}

	return sum / float64(len(line))
}

func averageFontSize(line []pdf.Text) float64 {
	if len(line) == 0 {
		return 0
	}

	var sum float64
	for _, item := range line {
		sum += item.FontSize
	}

	return sum / float64(len(line))
}

func estimateTokenCount(text string) int {
	if strings.TrimSpace(text) == "" {
		return 0
	}

	return len(strings.Fields(text))
}

func IsNotFound(err error) bool {
	return errors.Is(err, research.ErrResearchItemNotFound)
}
