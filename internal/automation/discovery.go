package automation

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/chronicler"
	"github.com/Hrishnugg/AutoLab/internal/council"
	"github.com/Hrishnugg/AutoLab/internal/discoverymesh"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/ingest"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/reviewer"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

type DiscoveryLoop struct {
	logger                *slog.Logger
	arxivSyncer           ingest.ArxivSyncer
	sourceSyncer          discoverysources.DefaultSyncer
	mesh                  discoverymesh.Planner
	scoutRunner           scout.Runner
	architect             architect.Runner
	reviewer              reviewer.Runner
	council               council.Runner
	engineerDispatch      engineer.Dispatcher
	engineer2Dispatch     engineer.Dispatcher
	engineerSync          engineer.Syncer
	chronicler            chronicler.Runner
	manifestRebuild       manifests.Rebuilder
	memoryEmbed           memory.Embedder
	interval              time.Duration
	webInterval           time.Duration
	runOnStartup          bool
	scoutLimit            int
	architectLimit        int
	reviewLimit           int
	councilLimit          int
	engineerDispatchLimit int
	engineerSyncLimit     int
	memoryEmbedLimit      int
	lastWebSync           time.Time
}

func NewDiscoveryLoop(
	logger *slog.Logger,
	arxivSyncer ingest.ArxivSyncer,
	sourceSyncer discoverysources.DefaultSyncer,
	mesh discoverymesh.Planner,
	scoutRunner scout.Runner,
	architectRunner architect.Runner,
	reviewerRunner reviewer.Runner,
	councilRunner council.Runner,
	engineerDispatcher engineer.Dispatcher,
	engineer2Dispatcher engineer.Dispatcher,
	engineerSyncer engineer.Syncer,
	chroniclerRunner chronicler.Runner,
	manifestRebuilder manifests.Rebuilder,
	memoryEmbedder memory.Embedder,
	interval time.Duration,
	webInterval time.Duration,
	runOnStartup bool,
	scoutLimit int,
	architectLimit int,
	reviewLimit int,
	councilLimit int,
	engineerDispatchLimit int,
	engineerSyncLimit int,
	memoryEmbedLimit int,
) *DiscoveryLoop {
	return &DiscoveryLoop{
		logger:                logger,
		arxivSyncer:           arxivSyncer,
		sourceSyncer:          sourceSyncer,
		mesh:                  mesh,
		scoutRunner:           scoutRunner,
		architect:             architectRunner,
		reviewer:              reviewerRunner,
		council:               councilRunner,
		engineerDispatch:      engineerDispatcher,
		engineer2Dispatch:     engineer2Dispatcher,
		engineerSync:          engineerSyncer,
		chronicler:            chroniclerRunner,
		manifestRebuild:       manifestRebuilder,
		memoryEmbed:           memoryEmbedder,
		interval:              interval,
		webInterval:           webInterval,
		runOnStartup:          runOnStartup,
		scoutLimit:            scoutLimit,
		architectLimit:        architectLimit,
		reviewLimit:           reviewLimit,
		councilLimit:          councilLimit,
		engineerDispatchLimit: engineerDispatchLimit,
		engineerSyncLimit:     engineerSyncLimit,
		memoryEmbedLimit:      memoryEmbedLimit,
	}
}

func (d *DiscoveryLoop) Run(ctx context.Context) {
	useMesh := d.mesh != nil
	hasEngineerDispatch := d.engineerDispatch != nil || d.engineer2Dispatch != nil
	if d.arxivSyncer == nil || (!useMesh && d.scoutRunner == nil) || d.architect == nil || d.reviewer == nil || d.council == nil || !hasEngineerDispatch || d.engineerSync == nil || d.chronicler == nil || d.manifestRebuild == nil || d.memoryEmbed == nil || d.interval <= 0 {
		d.logger.Warn(
			"background discovery loop disabled",
			"has_arxiv_syncer", d.arxivSyncer != nil,
			"has_mesh", d.mesh != nil,
			"has_scout_runner", d.scoutRunner != nil,
			"has_architect_runner", d.architect != nil,
			"has_reviewer_runner", d.reviewer != nil,
			"has_council_runner", d.council != nil,
			"has_engineer_dispatcher", d.engineerDispatch != nil,
			"has_engineer2_dispatcher", d.engineer2Dispatch != nil,
			"has_engineer_syncer", d.engineerSync != nil,
			"has_chronicler_runner", d.chronicler != nil,
			"has_manifest_rebuilder", d.manifestRebuild != nil,
			"has_memory_embedder", d.memoryEmbed != nil,
			"interval", d.interval.String(),
		)
		return
	}

	if d.runOnStartup {
		d.runCycle(ctx)
	}

	ticker := time.NewTicker(d.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			d.logger.Info("background discovery loop stopped")
			return
		case <-ticker.C:
			d.runCycle(ctx)
		}
	}
}

func (d *DiscoveryLoop) RunCycle(ctx context.Context) error {
	return d.runCycle(ctx)
}

func (d *DiscoveryLoop) runCycle(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	d.logger.Info("starting discovery cycle")

	syncResult, err := d.arxivSyncer.SyncArxiv(ctx, ingest.SyncRequest{})
	if err != nil {
		d.logger.Error("discovery cycle arxiv sync failed", "error", err)
		return fmt.Errorf("arxiv sync: %w", err)
	}

	additionalFetched := 0
	additionalPersisted := 0
	webFetched := 0
	webPersisted := 0
	meshBatchID := ""
	meshMergeBatchID := ""
	scoutResult := scout.RunResult{}
	if d.mesh != nil {
		meshResult, err := d.mesh.PlanBatch(ctx, discoverymesh.BatchRequest{
			TriggerKind: "background",
		})
		if err != nil {
			d.logger.Error("discovery cycle mesh batch failed", "error", err)
			return fmt.Errorf("mesh discovery batch: %w", err)
		}
		meshBatchID = meshResult.BatchID
		arxivMergeResult, err := d.mesh.RunMerge(ctx, discoverymesh.MergeRequest{
			Limit:  d.scoutLimit,
			Source: "arxiv",
		})
		if err != nil {
			d.logger.Error("discovery cycle arxiv merge batch failed", "error", err)
			return fmt.Errorf("mesh arxiv merge batch: %w", err)
		}
		meshMergeBatchID = arxivMergeResult.BatchID
	} else if d.sourceSyncer != nil {
		additionalResults, err := d.sourceSyncer.SyncDefaults(ctx)
		if err != nil {
			d.logger.Error("discovery cycle source sync failed", "error", err)
		} else {
			for _, result := range additionalResults {
				additionalFetched += result.Fetched
				additionalPersisted += result.Persisted
			}
		}
	}

	if d.mesh == nil && d.sourceSyncer != nil && d.webInterval > 0 && (d.lastWebSync.IsZero() || time.Since(d.lastWebSync) >= d.webInterval) {
		webResults, err := d.sourceSyncer.SyncWebDefaults(ctx)
		if err != nil {
			d.logger.Error("discovery cycle web sync failed", "error", err)
		} else {
			for _, result := range webResults {
				webFetched += result.Fetched
				webPersisted += result.Persisted
			}
			d.lastWebSync = time.Now().UTC()
		}
	}

	if d.mesh == nil {
		var err error
		scoutResult, err = d.scoutRunner.Run(ctx, scout.RunRequest{Limit: d.scoutLimit})
		if err != nil {
			d.logger.Error("discovery cycle scout run failed", "error", err)
			return fmt.Errorf("scout run: %w", err)
		}
	}

	architectResult, err := d.architect.Run(ctx, architect.RunRequest{Limit: d.architectLimit})
	if err != nil {
		d.logger.Error("discovery cycle architect run failed", "error", err)
		return fmt.Errorf("architect run: %w", err)
	}

	reviewResult, err := d.reviewer.Run(ctx, reviewer.RunRequest{Limit: d.reviewLimit})
	if err != nil {
		d.logger.Error("discovery cycle review run failed", "error", err)
		return fmt.Errorf("review run: %w", err)
	}

	councilResult, err := d.council.Run(ctx, council.RunRequest{Limit: d.councilLimit})
	if err != nil {
		d.logger.Error("discovery cycle council run failed", "error", err)
		return fmt.Errorf("council run: %w", err)
	}

	engineerDispatchResult := engineer.DispatchResult{}
	engineer2DispatchResult := engineer.DispatchResult{}
	if d.engineer2Dispatch != nil {
		engineer2DispatchResult, err = d.engineer2Dispatch.Dispatch(ctx, engineer.DispatchRequest{Limit: d.engineerDispatchLimit})
		if err != nil {
			d.logger.Error("discovery cycle engineer2 dispatch failed", "error", err)
			return fmt.Errorf("engineer2 dispatch: %w", err)
		}
	} else if d.engineerDispatch != nil {
		engineerDispatchResult, err = d.engineerDispatch.Dispatch(ctx, engineer.DispatchRequest{Limit: d.engineerDispatchLimit})
		if err != nil {
			d.logger.Error("discovery cycle engineer dispatch failed", "error", err)
			return fmt.Errorf("engineer dispatch: %w", err)
		}
	} else {
		return fmt.Errorf("engineer dispatch: dispatcher not configured")
	}

	engineerSyncResult, err := d.engineerSync.Sync(ctx, engineer.SyncRequest{Limit: d.engineerSyncLimit})
	if err != nil {
		d.logger.Error("discovery cycle engineer sync failed", "error", err)
		return fmt.Errorf("engineer sync: %w", err)
	}

	chroniclerResult, err := d.chronicler.Run(ctx, chronicler.RunRequest{Limit: d.engineerSyncLimit})
	if err != nil {
		d.logger.Error("discovery cycle chronicler run failed", "error", err)
		return fmt.Errorf("chronicler run: %w", err)
	}

	manifestPublished := chroniclerResult.Published > 0

	memoryResult, err := d.memoryEmbed.Run(ctx, memory.RunRequest{Limit: d.memoryEmbedLimit})
	if err != nil {
		d.logger.Error("discovery cycle memory embedding failed", "error", err)
		return fmt.Errorf("memory embedding: %w", err)
	}

	d.logger.Info(
		"completed discovery cycle",
		"fetched", syncResult.Fetched,
		"persisted", syncResult.Persisted,
		"source_fetched", additionalFetched,
		"source_persisted", additionalPersisted,
		"web_fetched", webFetched,
		"web_persisted", webPersisted,
		"mesh_batch_id", meshBatchID,
		"mesh_merge_batch_id", meshMergeBatchID,
		"scout_processed", scoutResult.Processed,
		"scout_triaged", scoutResult.Triaged,
		"architect_processed", architectResult.Processed,
		"architect_proposed", architectResult.Proposed,
		"review_processed", reviewResult.Processed,
		"review_escalations", reviewResult.CouncilEscalations,
		"council_processed", councilResult.Processed,
		"council_resolved", councilResult.Resolved,
		"engineer_dispatched", engineerDispatchResult.Dispatched,
		"engineer2_dispatched", engineer2DispatchResult.Dispatched,
		"engineer_synced", engineerSyncResult.Processed,
		"reports_drafted", chroniclerResult.Drafted,
		"reports_published", chroniclerResult.Published,
		"manifest_published", manifestPublished,
		"memory_embedded_documents", memoryResult.EmbeddedDocuments,
	)

	return nil
}
