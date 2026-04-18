package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/fulltext"
	"github.com/Hrishnugg/AutoLab/internal/ingest"
)

func (h *Handler) ListResearchItems(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}

	query, args := buildListResearchItemsQuery(r)
	rows, err := h.db.Query(r.Context(), query, args...)
	if err != nil {
		h.serverError(w, err)
		return
	}
	defer rows.Close()

	type researchItem struct {
		ID                  string     `json:"id"`
		Kind                string     `json:"kind"`
		Source              string     `json:"source"`
		Title               string     `json:"title"`
		Status              string     `json:"status"`
		Domain              string     `json:"domain"`
		ScoutKey            string     `json:"scout_key"`
		ScoutRecommendation string     `json:"scout_recommendation"`
		ScoutRelevance      float64    `json:"scout_relevance"`
		ScoutNovelty        float64    `json:"scout_novelty"`
		ScoutUrgency        float64    `json:"scout_urgency"`
		ScoutConfidence     float64    `json:"scout_confidence"`
		TasteVersion        string     `json:"taste_version"`
		TasteScore          float64    `json:"taste_score"`
		TasteConfidence     float64    `json:"taste_confidence"`
		HasPDFArtifact      bool       `json:"has_pdf_artifact"`
		HasFullText         bool       `json:"has_full_text"`
		PublishedAt         *time.Time `json:"published_at"`
		CreatedAt           time.Time  `json:"created_at"`
	}

	items := make([]researchItem, 0)
	for rows.Next() {
		var item researchItem
		if err := rows.Scan(
			&item.ID,
			&item.Kind,
			&item.Source,
			&item.Title,
			&item.Status,
			&item.Domain,
			&item.ScoutKey,
			&item.ScoutRecommendation,
			&item.ScoutRelevance,
			&item.ScoutNovelty,
			&item.ScoutUrgency,
			&item.ScoutConfidence,
			&item.TasteVersion,
			&item.TasteScore,
			&item.TasteConfidence,
			&item.HasPDFArtifact,
			&item.HasFullText,
			&item.PublishedAt,
			&item.CreatedAt,
		); err != nil {
			h.serverError(w, err)
			return
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func buildListResearchItemsQuery(r *http.Request) (string, []any) {
	clauses := []string{"1=1"}
	args := make([]any, 0, 5)
	queryValues := r.URL.Query()
	appendQueryFilter(&clauses, &args, "research_items.status", queryValues.Get("status"))
	appendQueryFilter(&clauses, &args, "research_items.kind", queryValues.Get("kind"))
	appendQueryFilter(&clauses, &args, "research_items.domain", queryValues.Get("domain"))
	appendQueryFilter(&clauses, &args, "research_items.source", queryValues.Get("source"))
	args = append(args, parseLimit(r))

	return fmt.Sprintf(`
		SELECT
			id::text,
			kind,
			source,
			title,
			status,
			domain,
			COALESCE(sf.scout_key, '') AS scout_key,
			COALESCE(sf.recommendation, '') AS scout_recommendation,
			COALESCE(sf.relevance_score, 0) AS scout_relevance,
			COALESCE(sf.novelty_score, 0) AS scout_novelty,
			COALESCE(sf.urgency_score, 0) AS scout_urgency,
			COALESCE(sf.confidence, 0) AS scout_confidence,
			COALESCE(ts.version_name, '') AS taste_version,
			COALESCE(ts.final_score, 0) AS taste_score,
			COALESCE(ts.confidence, 0) AS taste_confidence,
			EXISTS (
				SELECT 1
				FROM artifacts a
				WHERE a.owner_kind = 'research_item'
				  AND a.owner_id = research_items.id
				  AND a.artifact_kind = 'source_pdf'
			) AS has_pdf_artifact,
			EXISTS (
				SELECT 1
				FROM source_documents sd
				WHERE sd.research_item_id = research_items.id
				  AND sd.content_type = 'full_text'
			) AS has_full_text,
			published_at,
			created_at
		FROM research_items
		LEFT JOIN LATERAL (
			SELECT scout_key, recommendation, relevance_score, novelty_score, urgency_score, confidence
			FROM scout_findings sf
			WHERE sf.research_item_id = research_items.id
			  AND sf.scout_key = 'merged__all'
			ORDER BY sf.updated_at DESC
			LIMIT 1
		) sf ON TRUE
		LEFT JOIN LATERAL (
			SELECT tsv.name AS version_name, ts.final_score, ts.confidence
			FROM taste_scores ts
			JOIN taste_score_versions tsv ON tsv.id = ts.version_id
			WHERE ts.target_kind = 'research_item'
			  AND ts.target_id = research_items.id
			ORDER BY ts.scored_at DESC
			LIMIT 1
		) ts ON TRUE
		WHERE %s
		ORDER BY research_items.created_at DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)), args
}

func (h *Handler) TriggerArxivIngest(w http.ResponseWriter, r *http.Request) {
	if h.arxivSync == nil {
		notImplemented(w, "arxiv ingest")
		return
	}

	var request struct {
		Categories []string `json:"categories"`
		MaxResults int      `json:"max_results"`
	}

	if r.Body != nil {
		defer r.Body.Close()

		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_json", "")
			return
		}
	}

	result, err := h.arxivSync.SyncArxiv(r.Context(), ingest.SyncRequest{
		Categories: request.Categories,
		MaxResults: request.MaxResults,
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) HydrateResearchItemFullText(w http.ResponseWriter, r *http.Request) {
	if h.fullText == nil {
		notImplemented(w, "full text hydration")
		return
	}

	researchItemID := chi.URLParam(r, "id")
	if researchItemID == "" {
		writeError(w, http.StatusBadRequest, "missing_research_item_id", "")
		return
	}

	result, err := h.fullText.HydrateResearchItem(r.Context(), researchItemID)
	if err != nil {
		if fulltext.IsNotFound(err) {
			writeError(w, http.StatusNotFound, "research_item_not_found", "")
			return
		}
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}
