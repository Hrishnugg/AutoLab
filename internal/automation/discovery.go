package automation

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/ingest"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

type DiscoveryLoop struct {
	logger                *slog.Logger
	arxivSyncer           ingest.ArxivSyncer
	scoutRunner           scout.Runner
	architect             architect.Runner
	engineerDispatch      engineer.Dispatcher
	engineerSync          engineer.Syncer
	interval              time.Duration
	runOnStartup          bool
	scoutLimit            int
	architectLimit        int
	engineerDispatchLimit int
	engineerSyncLimit     int
}

func NewDiscoveryLoop(
	logger *slog.Logger,
	arxivSyncer ingest.ArxivSyncer,
	scoutRunner scout.Runner,
	architectRunner architect.Runner,
	engineerDispatcher engineer.Dispatcher,
	engineerSyncer engineer.Syncer,
	interval time.Duration,
	runOnStartup bool,
	scoutLimit int,
	architectLimit int,
	engineerDispatchLimit int,
	engineerSyncLimit int,
) *DiscoveryLoop {
	return &DiscoveryLoop{
		logger:                logger,
		arxivSyncer:           arxivSyncer,
		scoutRunner:           scoutRunner,
		architect:             architectRunner,
		engineerDispatch:      engineerDispatcher,
		engineerSync:          engineerSyncer,
		interval:              interval,
		runOnStartup:          runOnStartup,
		scoutLimit:            scoutLimit,
		architectLimit:        architectLimit,
		engineerDispatchLimit: engineerDispatchLimit,
		engineerSyncLimit:     engineerSyncLimit,
	}
}

func (d *DiscoveryLoop) Run(ctx context.Context) {
	if d.arxivSyncer == nil || d.scoutRunner == nil || d.architect == nil || d.engineerDispatch == nil || d.engineerSync == nil || d.interval <= 0 {
		d.logger.Warn(
			"background discovery loop disabled",
			"has_arxiv_syncer", d.arxivSyncer != nil,
			"has_scout_runner", d.scoutRunner != nil,
			"has_architect_runner", d.architect != nil,
			"has_engineer_dispatcher", d.engineerDispatch != nil,
			"has_engineer_syncer", d.engineerSync != nil,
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

	scoutResult, err := d.scoutRunner.Run(ctx, scout.RunRequest{Limit: d.scoutLimit})
	if err != nil {
		d.logger.Error("discovery cycle scout run failed", "error", err)
		return fmt.Errorf("scout run: %w", err)
	}

	architectResult, err := d.architect.Run(ctx, architect.RunRequest{Limit: d.architectLimit})
	if err != nil {
		d.logger.Error("discovery cycle architect run failed", "error", err)
		return fmt.Errorf("architect run: %w", err)
	}

	engineerDispatchResult, err := d.engineerDispatch.Dispatch(ctx, engineer.DispatchRequest{Limit: d.engineerDispatchLimit})
	if err != nil {
		d.logger.Error("discovery cycle engineer dispatch failed", "error", err)
		return fmt.Errorf("engineer dispatch: %w", err)
	}

	engineerSyncResult, err := d.engineerSync.Sync(ctx, engineer.SyncRequest{Limit: d.engineerSyncLimit})
	if err != nil {
		d.logger.Error("discovery cycle engineer sync failed", "error", err)
		return fmt.Errorf("engineer sync: %w", err)
	}

	d.logger.Info(
		"completed discovery cycle",
		"fetched", syncResult.Fetched,
		"persisted", syncResult.Persisted,
		"scout_processed", scoutResult.Processed,
		"scout_triaged", scoutResult.Triaged,
		"architect_processed", architectResult.Processed,
		"architect_proposed", architectResult.Proposed,
		"engineer_dispatched", engineerDispatchResult.Dispatched,
		"engineer_synced", engineerSyncResult.Processed,
	)

	return nil
}
