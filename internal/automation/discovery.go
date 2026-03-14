package automation

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/ingest"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

type DiscoveryLoop struct {
	logger       *slog.Logger
	arxivSyncer  ingest.ArxivSyncer
	scoutRunner  scout.Runner
	interval     time.Duration
	runOnStartup bool
	scoutLimit   int
}

func NewDiscoveryLoop(
	logger *slog.Logger,
	arxivSyncer ingest.ArxivSyncer,
	scoutRunner scout.Runner,
	interval time.Duration,
	runOnStartup bool,
	scoutLimit int,
) *DiscoveryLoop {
	return &DiscoveryLoop{
		logger:       logger,
		arxivSyncer:  arxivSyncer,
		scoutRunner:  scoutRunner,
		interval:     interval,
		runOnStartup: runOnStartup,
		scoutLimit:   scoutLimit,
	}
}

func (d *DiscoveryLoop) Run(ctx context.Context) {
	if d.arxivSyncer == nil || d.scoutRunner == nil || d.interval <= 0 {
		d.logger.Warn("background discovery loop disabled", "has_arxiv_syncer", d.arxivSyncer != nil, "has_scout_runner", d.scoutRunner != nil, "interval", d.interval.String())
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

	d.logger.Info(
		"completed discovery cycle",
		"fetched", syncResult.Fetched,
		"persisted", syncResult.Persisted,
		"scout_processed", scoutResult.Processed,
		"scout_triaged", scoutResult.Triaged,
	)

	return nil
}
