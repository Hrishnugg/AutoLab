package engineer2

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/engineer"
)

var (
	ErrSessionNotSupervised = errors.New("engineer2 session not supervised")
	ErrPostRunBacklogged    = errors.New("engineer2 post-run queue full")
)

type PostRunInput struct {
	ExperimentID         string
	ProposalID           string
	ThreadID             string
	RunID                string
	ParentRunID          string
	ProviderName         string
	ProviderRunID        string
	Status               string
	WorkspaceURI         string
	GitSHA               string
	IterationNumber      int
	MetricsJSON          json.RawMessage
	CostCents            int64
	StartedAt            *time.Time
	FinishedAt           *time.Time
	Summary              string
	FailureSummary       string
	FailureClass         string
	FailureStage         string
	ProviderMetadataJSON json.RawMessage
	LogPayloadJSON       json.RawMessage
}

func (d *Dispatcher) HandlePostRun(ctx context.Context, in engineer.PostRunCriticInput) error {
	if d == nil {
		return ErrSessionNotSupervised
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	input := postRunInputFromEngineer(in)
	if strings.TrimSpace(input.ExperimentID) == "" {
		return fmt.Errorf("post-run input requires experiment id")
	}

	d.inFlightM.Lock()
	item := d.inFlight[input.ExperimentID]
	d.inFlightM.Unlock()
	if item == nil || item.session == nil {
		return ErrSessionNotSupervised
	}
	return item.session.submitPostRun(input)
}

func postRunInputFromEngineer(in engineer.PostRunCriticInput) PostRunInput {
	return PostRunInput{
		ExperimentID:         strings.TrimSpace(in.ExperimentID),
		ProposalID:           strings.TrimSpace(in.ProposalID),
		ThreadID:             strings.TrimSpace(in.ThreadID),
		RunID:                strings.TrimSpace(in.RunID),
		ParentRunID:          strings.TrimSpace(in.ParentRunID),
		ProviderName:         strings.TrimSpace(in.ProviderName),
		ProviderRunID:        strings.TrimSpace(in.ProviderRunID),
		Status:               strings.TrimSpace(in.Status),
		WorkspaceURI:         strings.TrimSpace(in.WorkspaceURI),
		GitSHA:               strings.TrimSpace(in.GitSHA),
		IterationNumber:      in.IterationNumber,
		MetricsJSON:          append(json.RawMessage(nil), in.MetricsJSON...),
		CostCents:            in.CostCents,
		StartedAt:            in.StartedAt,
		FinishedAt:           in.FinishedAt,
		Summary:              strings.TrimSpace(in.Summary),
		FailureSummary:       strings.TrimSpace(in.FailureSummary),
		FailureClass:         strings.TrimSpace(in.FailureClass),
		FailureStage:         strings.TrimSpace(in.FailureStage),
		ProviderMetadataJSON: append(json.RawMessage(nil), in.ProviderMetadataJSON...),
		LogPayloadJSON:       append(json.RawMessage(nil), in.LogPayloadJSON...),
	}
}
