# Findings Hardening Pass 2 (§3.8–§3.16) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Address every remaining open finding (§3.8–§3.16) in `current-state-findings-2026-06-08.md`, continuing the hardening pass that already closed §3.1–§3.7 on branch `codex/production-hardening-memory-admin-proposals`.

**Architecture:** Each finding becomes a self-contained task with its own tests and commit, mirroring the per-item commit style already on this branch. Items that are deliberate design deferrals (§3.8b container isolation, §3.11 score-table consolidation) are addressed by precise documentation rather than code. The findings doc gets a "Status: addressed" subsection per item at the end.

**Tech Stack:** Go 1.25.5, PostgreSQL 17 + pgvector, chi, pgx/v5, GitHub Actions. No frontend changes required.

**Migration numbering:** latest applied is `000040_modal_run_reconciliation`. New migrations are `000041` (engineer session MCP token hash) and `000042` (memory HNSW index).

**Windows note:** the dev host is Windows; known pre-existing test noise is python-dependent packages (`local_python`, `socialnews`, `websearch`) and gofmt CRLF noise. Verify with targeted package tests; run DB-gated tests against local Postgres (`make db-up` if not running) with `AUTOLAB_RUN_DB_INTEGRATION=1 AUTOLAB_TEST_ADMIN_DATABASE_URL=postgres://lab:lab@localhost:5432/postgres?sslmode=disable`.

---

### Task 1: §3.8a — Persist + validate the engineer MCP bearer token

The token `session:<id>:<48-hex>` is generated in `internal/engineer2/dispatcher.go:610` but only the `<id>` part is ever checked (`internal/mcpserver/session.go:44-47`, `session_helpers.go:27`). Fix: store `sha256(full token)` on `engineer_sessions`, validate constant-time in `currentEngineerSessionContext`. Legacy sessions (empty hash) keep working.

**Files:**
- Create: `migrations/000041_engineer_session_mcp_token.up.sql`, `.down.sql`
- Modify: `internal/research/engineer_mcp.go` (struct + query), `internal/research/engineer_contracts.go` (new setter)
- Modify: `internal/engineer2/dispatcher.go:213` (persist hash after generation)
- Modify: `internal/mcpserver/session_helpers.go` (validate)
- Test: `internal/mcpserver/session_helpers_test.go` (new), `internal/research/engineer_mcp_token_test.go` (DB-gated, new)

- [ ] **Step 1: Write the migration**

`migrations/000041_engineer_session_mcp_token.up.sql`:
```sql
ALTER TABLE engineer_sessions
  ADD COLUMN IF NOT EXISTS mcp_token_sha256 TEXT NOT NULL DEFAULT '';
```

`migrations/000041_engineer_session_mcp_token.down.sql`:
```sql
ALTER TABLE engineer_sessions
  DROP COLUMN IF EXISTS mcp_token_sha256;
```

- [ ] **Step 2: Add the hash helper + setter + context field in `internal/research`**

In `internal/research/engineer_mcp.go`, add to imports `crypto/sha256`, `encoding/hex`. Add exported helper near the top:

```go
// HashEngineerMCPToken returns the hex sha256 of a session MCP bearer token.
// Shared by the engineer2 dispatcher (write side) and the MCP server (verify side).
func HashEngineerMCPToken(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}
```

Add field to `EngineerSessionContext` (json:"-" so it never leaks into MCP tool output):
```go
	MCPTokenSHA256       string            `json:"-"`
```

In `GetEngineerSessionContext` SELECT, add after `es.id::text,`:
```sql
				COALESCE(es.mcp_token_sha256, '') AS mcp_token_sha256,
```
and the matching `&item.MCPTokenSHA256,` after `&item.SessionID,` in `.Scan(...)`.

In `internal/research/engineer_contracts.go`, add (modeled on `SetEngineerSessionOpenCodeSessionID` at line 580):
```go
func (s *Store) SetEngineerSessionMCPTokenHash(ctx context.Context, sessionID, tokenSHA256 string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	tag, err := s.db.Exec(ctx, `
		UPDATE engineer_sessions
		SET mcp_token_sha256 = $2, updated_at = NOW()
		WHERE id = $1::uuid
	`, sessionID, tokenSHA256)
	if err != nil {
		return fmt.Errorf("set engineer session mcp token hash: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("engineer session %s not found", sessionID)
	}
	return nil
}
```
(Match the exact error-style of the neighboring setter when editing.)

- [ ] **Step 3: Persist the hash in the dispatcher**

`internal/engineer2/dispatcher.go` after line 216 (token generated, before `buildWorkspaceSeedFiles`):
```go
	if err := d.deps.Store.SetEngineerSessionMCPTokenHash(ctx, sessionRow.ID, research.HashEngineerMCPToken(token)); err != nil {
		return research.Experiment{}, research.ExperimentRun{}, false, err
	}
```
The `Store` dep is an interface in engineer2 (check its definition; add `SetEngineerSessionMCPTokenHash(ctx context.Context, sessionID, tokenSHA256 string) error` to it and to any test fakes that implement it).

- [ ] **Step 4: Validate in the MCP server**

`internal/mcpserver/session_helpers.go` — add `"crypto/subtle"` import; after the `if !ok { session_not_found }` block:
```go
	if stored := strings.TrimSpace(item.MCPTokenSHA256); stored != "" {
		presented := research.HashEngineerMCPToken(sc.Token)
		if subtle.ConstantTimeCompare([]byte(presented), []byte(stored)) != 1 {
			return research.EngineerSessionContext{}, toolError("invalid_session_token", "Authorization token does not match this engineer session")
		}
	}
```

- [ ] **Step 5: Write the failing tests, run, implement, re-run**

`internal/mcpserver/session_helpers_test.go` (same package, fake loader):
```go
package mcpserver

import (
	"context"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type fakeSessionLoader struct{ item research.EngineerSessionContext }

func (f *fakeSessionLoader) GetEngineerSessionContext(ctx context.Context, sessionID string) (research.EngineerSessionContext, bool, error) {
	return f.item, true, nil
}

func TestCurrentEngineerSessionContextValidatesTokenHash(t *testing.T) {
	token := "session:sess-1:deadbeef"
	loader := &fakeSessionLoader{item: research.EngineerSessionContext{
		SessionID:      "sess-1",
		MCPTokenSHA256: research.HashEngineerMCPToken(token),
	}}

	ctx := WithSession(context.Background(), SessionContext{SessionID: "sess-1", Token: token})
	if _, err := currentEngineerSessionContext(ctx, loader); err != nil {
		t.Fatalf("expected matching token to be accepted, got %v", err)
	}

	ctx = WithSession(context.Background(), SessionContext{SessionID: "sess-1", Token: "session:sess-1:wrongsuffix"})
	_, err := currentEngineerSessionContext(ctx, loader)
	typed, ok := err.(*ToolCallError)
	if !ok || typed.Code != "invalid_session_token" {
		t.Fatalf("expected invalid_session_token for wrong suffix, got %#v", err)
	}
}

func TestCurrentEngineerSessionContextAllowsLegacySessionsWithoutHash(t *testing.T) {
	loader := &fakeSessionLoader{item: research.EngineerSessionContext{SessionID: "sess-1"}}
	ctx := WithSession(context.Background(), SessionContext{SessionID: "sess-1", Token: "session:sess-1:anything"})
	if _, err := currentEngineerSessionContext(ctx, loader); err != nil {
		t.Fatalf("expected legacy session (no stored hash) to be accepted, got %v", err)
	}
}
```

Run: `go test ./internal/mcpserver -count=1` → PASS. Also `go test ./internal/engineer2 -count=1` (fakes updated). DB-gated round-trip (setter + context query) added to the existing engineer/MCP contract test file in `internal/research` if one exists; otherwise new `engineer_mcp_token_test.go` using `testdb`.

- [ ] **Step 6: Commit** — `git add -A && git commit -m "Persist and validate engineer MCP session tokens"`

---

### Task 2: §3.8c — Enforce per-iteration turn and token caps in the supervisor

`ENGINEER_TURNS_PER_ITERATION` and `ENGINEER_TOKENS_PER_ITERATION` are loaded into config but never enforced (`internal/engineer2/budget.go:37-52` checks aggregates only). Fix: add per-iteration caps to `Budget`/`BudgetState`/`Check`, compute current-iteration usage in `RefreshUsageState`, wire from app config. `ENGINEER_TOKENS_PER_TURN` stays advisory (documented) — usage rolls up on `session.idle`, so a per-turn check would fire at the same time as the per-iteration check anyway.

**Files:**
- Modify: `internal/engineer2/budget.go`, `internal/engineer2/session.go:674-710`, `internal/engineer2/dispatcher.go:420-428` (+ engineer2 `Config` struct fields ~line 44), `internal/app/app.go:846-851`
- Modify: `internal/engineer/service.go:1669` (classify the two new reasons — done fully in Task 4's round-trip test)
- Test: `internal/engineer2/session_test.go` (extend `Check` table), `internal/engineer2/budget_test.go` or same file (iteration-usage helper)

- [ ] **Step 1: Extend Budget/BudgetState/Check**

`internal/engineer2/budget.go`:
```go
type Budget struct {
	IterationCap       int
	TotalTurnsCap      int
	TurnsPerIteration  int
	TokensPerIteration int64
	TotalCostCents     int64
	WallClock          time.Duration
	DiskHardBytes      int64
}

type BudgetState struct {
	IterationCount  int
	TotalTurns      int
	IterationTurns  int
	IterationTokens int64
	TotalCostCents  int64
	StartedAt       time.Time
	Elapsed         time.Duration
	DiskBytes       int64
}
```
New cases in `Check`, inserted after the `TotalTurnsCap` case:
```go
	case budget.TurnsPerIteration > 0 && state.IterationTurns > budget.TurnsPerIteration:
		return &BudgetBreach{Reason: "iteration_turns", TerminalStatus: "budget_exceeded"}
	case budget.TokensPerIteration > 0 && state.IterationTokens > budget.TokensPerIteration:
		return &BudgetBreach{Reason: "iteration_tokens", TerminalStatus: "budget_exceeded"}
```

- [ ] **Step 2: Compute current-iteration usage**

Pure helper in `budget.go` (testable without a store):
```go
// currentIterationUsage returns the turn count and token total (in+out) of the
// highest-numbered iteration, which is the one currently authoring.
func currentIterationUsage(iterations []research.EngineerIteration) (turns int, tokens int64) {
	maxNumber := -1
	for _, it := range iterations {
		if it.IterationNumber > maxNumber {
			maxNumber = it.IterationNumber
			turns = it.TurnCount
			tokens = it.TokensIn + it.TokensOut
		}
	}
	return turns, tokens
}
```
(Confirm field names `IterationNumber`/`TurnCount`/`TokensIn`/`TokensOut` on `research.EngineerIteration` before writing; adjust if different.)

In `session.go` `RefreshUsageState` (line 692 region):
```go
	totalTurns := 0
	for _, iteration := range iterations {
		totalTurns += iteration.TurnCount
	}
	iterTurns, iterTokens := currentIterationUsage(iterations)

	s.mu.Lock()
	s.state.IterationCount = row.IterationCount
	s.state.TotalTurns = totalTurns
	s.state.IterationTurns = iterTurns
	s.state.IterationTokens = iterTokens
	...
```

- [ ] **Step 3: Wire config**

engineer2 `Config` struct (dispatcher.go ~line 44): add `EngineerTokensPerIteration int` next to `EngineerTurnsPerIteration`. `buildBudget()`:
```go
func (d *Dispatcher) buildBudget() Budget {
	return Budget{
		IterationCap:       d.deps.Config.EngineerIterationCap,
		TotalTurnsCap:      d.deps.Config.EngineerTotalTurnsCap,
		TurnsPerIteration:  d.deps.Config.EngineerTurnsPerIteration,
		TokensPerIteration: int64(d.deps.Config.EngineerTokensPerIteration),
		TotalCostCents:     d.deps.Config.EngineerTotalCostCents,
		WallClock:          d.deps.Config.EngineerSessionTimeout,
		DiskHardBytes:      d.deps.Config.EngineerDiskHardQuotaMB * 1024 * 1024,
	}
}
```
`internal/app/app.go:846` block: add `EngineerTokensPerIteration: cfg.EngineerTokensPerIteration,`.

- [ ] **Step 4: Tests**

Extend the `Check` table in `session_test.go` (line 72 region):
```go
		{
			name:   "iteration turns",
			budget: Budget{TurnsPerIteration: 5},
			state:  BudgetState{IterationTurns: 6},
			want:   "iteration_turns",
			status: "budget_exceeded",
		},
		{
			name:   "iteration tokens",
			budget: Budget{TokensPerIteration: 1000},
			state:  BudgetState{IterationTokens: 1001},
			want:   "iteration_tokens",
			status: "budget_exceeded",
		},
```
New `TestCurrentIterationUsage` asserting the highest-numbered iteration's turns/tokens are picked (not the sum).

Run: `go test ./internal/engineer2 ./internal/app -count=1` → PASS.

- [ ] **Step 5: Commit** — `git commit -m "Enforce per-iteration turn and token budgets"`

---

### Task 3: §3.9 — Per-stage / per-candidate failure isolation

**Files:**
- Modify: `internal/automation/discovery.go:149-305` (stage isolation), `internal/architect/service.go:114-216` (per-candidate), `internal/chronicler/service.go:88-154` (per-candidate)
- Test: `internal/automation/discovery_test.go` (new continuation test), architect/chronicler covered by compile + existing tests (their stores are concrete `*research.Store`, so loop isolation is asserted via the discovery-loop fake test + DB-gated integration if cheap)

- [ ] **Step 1: DiscoveryLoop.runCycle — collect stage errors, keep going**

Pattern (apply to every abort stage: mesh batch/merge, scout, architect, reviewer, council, engineer dispatch, engineer sync, chronicler, memory embed; arxiv sync also becomes non-fatal):
```go
	var stageErrs []error
	failStage := func(stage string, err error) {
		d.logger.Error("discovery cycle stage failed", "stage", stage, "error", err)
		stageErrs = append(stageErrs, fmt.Errorf("%s: %w", stage, err))
	}
	...
	architectResult, err := d.architect.Run(ctx, architect.RunRequest{Limit: d.architectLimit})
	if err != nil {
		failStage("architect run", err)
	}
	...
	if err := ctx.Err(); err != nil {   // between stages: cancellation still aborts promptly
		return err
	}
	...
	return errors.Join(stageErrs...)
```
Keep the existing per-stage error log wording (the test asserts `"engineer2 dispatch"` appears in the returned error — `fmt.Errorf("engineer2 dispatch: %w", err)` inside `failStage` preserves that). Zero-value stage results flow into the summary log; that is safe.

- [ ] **Step 2: Test — failed stage does not skip downstream stages**

New test in `discovery_test.go` modeled on `TestDiscoveryLoopRunCycleReturnsEngineer2DispatchError` (line 192): give `fakeEngineerDispatcher{err: errors.New("boom")}` and assert (a) `RunCycle` returns an error containing `"engineer2 dispatch"`, and (b) `engineerSyncer.calls`, `chronicler.calls`, `memory.calls` are all ≥ 1 (add call counters to those fakes if missing — `fakeEngineerSyncer` already counts per line 150).

Run: `go test ./internal/automation -count=1` → PASS.

- [ ] **Step 3: architect.runSeedMode — per-candidate continue**

Add to `RunResult` (service.go:36): `Failed int` + `Errors []string` (json tags `failed`, `errors,omitempty`). Replace every per-candidate `return RunResult{}, err` inside the `for _, candidate := range candidates` loop (lines 141-210) with:
```go
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("candidate %s: %v", candidate.ResearchItemID, err))
			s.logger.Error("architect seed candidate failed", "research_item_id", candidate.ResearchItemID, "error", err)
			continue
```
(Use a small closure `failCandidate(err error)` to avoid 11 copies. `ListArchitectCandidates` failure still returns the error.) The scheduling side-effects (`refresher`/`strategic`/`scheduler` errors at lines 200-210) also record-and-continue rather than abort.

- [ ] **Step 4: chronicler.Run — per-candidate continue**

Add `Failed int` + `Errors []string` to chronicler `RunResult` (service.go:36). Replace per-candidate aborts at lines 111/116/120/138/146 with the same record-and-continue pattern keyed by `candidate.ExperimentID`.

- [ ] **Step 5: Verify + commit**

Run: `go test ./internal/automation ./internal/architect ./internal/chronicler ./internal/api -count=1` → PASS (api consumes RunResult JSON; additive fields are safe).
`git commit -m "Isolate per-stage and per-candidate pipeline failures"`

---

### Task 4: §3.10 — Sentinel errors, reason round-trip guard, response_format

**Files:**
- Modify: `internal/storage/local.go` (sentinels), `internal/api/operator_control.go:198-239` (errors.Is)
- Modify: `internal/engineer/service.go:1669` (export wrapper + 2 new budget reasons), new `internal/engineer2/failure_roundtrip_test.go`
- Modify: `internal/providers/openai_compat_chat.go:19-32` (response_format)
- Test: `internal/storage/local_test.go`, existing api tests, `internal/providers` compat tests

- [ ] **Step 1: Storage sentinels**

`internal/storage/local.go` top:
```go
var (
	ErrUnsupportedScheme   = errors.New("unsupported artifact scheme")
	ErrArtifactPathMissing = errors.New("artifact path missing")
	ErrArtifactEscapesRoot = errors.New("artifact path escapes configured root")
)
```
In `resolveURI`: `fmt.Errorf("%w %q", ErrUnsupportedScheme, parsed.Scheme)`, `ErrArtifactPathMissing` (bare), `ErrArtifactEscapesRoot` (bare). `ReadURI`'s `fmt.Errorf("read artifact: %w", err)` already wraps `fs.ErrNotExist` — leave as is.

- [ ] **Step 2: API classification via errors.Is**

`GetArtifactContent` switch becomes:
```go
		switch {
		case errors.Is(err, storage.ErrUnsupportedScheme),
			errors.Is(err, storage.ErrArtifactPathMissing),
			errors.Is(err, storage.ErrArtifactEscapesRoot):
			writeError(w, http.StatusBadRequest, "invalid_artifact_location", "")
		case errors.Is(err, fs.ErrNotExist):
			writeError(w, http.StatusNotFound, "artifact_content_not_found", "")
		default:
			h.serverError(w, err)
		}
```
(Import `io/fs`. This also fixes the Windows-only misclassification — "no such file or directory" never matches on Windows.) Note `h.artifactStore` is presumably an interface; the handler can still import `internal/storage` for the sentinels.

- [ ] **Step 3: Classify new budget reasons + export classifier seam**

`internal/engineer/service.go` `classifyExperimentFailure`: add after the `budget_total_turns` case:
```go
	case strings.HasPrefix(summary, "budget_iteration_turns"), strings.HasPrefix(summary, "budget_iteration_tokens"):
		return "engineer_budget_exceeded", "engineer_authoring", false, "raise_budget_or_review"
```
Add an exported thin wrapper so engineer2 can round-trip test without exporting internals:
```go
// ClassifyExperimentFailureSummary exposes failure classification for
// cross-package contract tests (engineer2 produces these reason strings).
func ClassifyExperimentFailureSummary(status, failureSummary string) (class, stage string, retryable bool, action string) {
	return classifyExperimentFailure(status, failureSummary)
}
```

- [ ] **Step 4: Round-trip guard test in engineer2**

`internal/engineer2/failure_roundtrip_test.go`:
```go
package engineer2

import (
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/engineer"
)

// Guards the string contract between engineer2 termination reasons and the v1
// engineer's failure classifier: every budget/timeout reason the supervisor can
// produce must classify to a specific engineer_* class, never the generic
// "execution" default.
func TestBudgetTerminationReasonsClassifyStructurally(t *testing.T) {
	breaches := []BudgetBreach{
		{Reason: "iteration_cap", TerminalStatus: "budget_exceeded"},
		{Reason: "total_turns", TerminalStatus: "budget_exceeded"},
		{Reason: "iteration_turns", TerminalStatus: "budget_exceeded"},
		{Reason: "iteration_tokens", TerminalStatus: "budget_exceeded"},
		{Reason: "total_cost_cents", TerminalStatus: "budget_exceeded"},
		{Reason: "disk_hard_quota", TerminalStatus: "budget_exceeded"},
		{Reason: "wall_clock", TerminalStatus: "timeout"},
	}
	for _, breach := range breaches {
		breach := breach
		t.Run(breach.Reason, func(t *testing.T) {
			reason := budgetTerminationReason(&breach)
			status := "failed"
			if breach.TerminalStatus == "timeout" {
				status = "timed_out"
			}
			class, stage, _, _ := engineer.ClassifyExperimentFailureSummary(status, reason)
			if stage == "execution" && class == "execution" {
				t.Fatalf("reason %q fell through to the generic execution class", reason)
			}
		})
	}
}
```
(If `engineer2` importing `engineer` creates a cycle, the wrapper test moves to `internal/engineer` and imports nothing — it can re-declare the reason strings via `engineer2.Check`-produced breaches only if no cycle; verify import direction first: automation calls `engineer2.Dispatch` with `engineer.DispatchRequest`, so engineer2→engineer already exists.)

- [ ] **Step 5: response_format for OpenAI-compatible chat (DeepSeek/Kimi)**

`internal/providers/openai_compat_chat.go` body map: add
```go
		"response_format": map[string]any{"type": "json_object"},
```
Keep `extractJSONObjectString` as defensive fallback. Update any request-shape assertions in `internal/providers` compat tests.

- [ ] **Step 6: Verify + commit**

Run: `go test ./internal/storage ./internal/api ./internal/engineer ./internal/engineer2 ./internal/providers -run 'TestBudget|TestClassify|TestGetArtifact|TestExtractJSON|TestOpenAICompat|TestDeepSeek|TestKimi|TestLocalStore' -count=1` then full packages minus python-dependent: `go test ./internal/storage ./internal/api ./internal/engineer ./internal/engineer2 -count=1` → PASS.
`git commit -m "Replace string matching with sentinels and reason contracts"`

---

### Task 5: §3.12 — Windows-portable file URIs, tests, provider HTTP clients

**Files:**
- Create: `internal/storage/uri.go`, `internal/storage/uri_test.go`
- Modify: `internal/storage/local.go:43,80-91`, `internal/providers/openai_analysis.go:639-648` (`filePathFromURI`), `internal/providers/modal.go:1159` + `internal/engineer/service.go:1600` (`workspacePathFromURI`), every `"file://" +` producer (grep)
- Modify: `internal/providers/anthropic_analysis.go:56-58`, `internal/providers/gemini_analysis.go:56-58`
- Modify tests: `internal/workspace/paths_test.go`, `internal/workspace/agents_test.go`, `internal/workspace/snapshot_test.go`

- [ ] **Step 1: URI helpers (no url.Parse — it chokes on `C:`)**

`internal/storage/uri.go`:
```go
package storage

import (
	"fmt"
	"path/filepath"
	"strings"
)

// FileURIFromPath renders an absolute filesystem path as a file:// URI.
// Unix:    /data/x        -> file:///data/x   (identical to the legacy format)
// Windows: C:\data\x      -> file:///C:/data/x
func FileURIFromPath(path string) string {
	slashed := filepath.ToSlash(path)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return "file://" + slashed
}

// PathFromFileURI resolves a file:// URI back to a native filesystem path.
// Accepts the canonical form plus legacy forms already persisted in the DB:
// file:///data/x, file:///C:/data/x, file://C:\data\x, file://C:/data/x.
func PathFromFileURI(uri string) (string, error) {
	trimmed := strings.TrimSpace(uri)
	rest, ok := strings.CutPrefix(trimmed, "file://")
	if !ok {
		scheme, _, found := strings.Cut(trimmed, "://")
		if !found {
			scheme = ""
		}
		return "", fmt.Errorf("%w %q", ErrUnsupportedScheme, scheme)
	}
	// Strip the slash in front of a Windows drive letter: /C:/data -> C:/data.
	if len(rest) >= 3 && rest[0] == '/' && rest[2] == ':' && isASCIILetter(rest[1]) {
		rest = rest[1:]
	}
	if strings.TrimSpace(rest) == "" {
		return "", ErrArtifactPathMissing
	}
	return filepath.FromSlash(rest), nil
}

func isASCIILetter(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}
```

`uri_test.go` table-tests both functions, including round-trip `PathFromFileURI(FileURIFromPath(p)) == filepath.Clean-ish p` for a Unix-style and a Windows-style input (expected values built with `filepath.FromSlash` so the test passes on both OSes), the legacy `file://C:\data\x` form, a non-file scheme → `ErrUnsupportedScheme`, and `file://` → `ErrArtifactPathMissing`.

- [ ] **Step 2: Use the helpers everywhere**

- `local.go:43` → `return FileURIFromPath(targetPath), nil`
- `local.go` `resolveURI`: replace the `url.Parse` block (lines 80-91) with:
```go
	targetPath, err := PathFromFileURI(storageURI)
	if err != nil {
		return "", err
	}
	targetPath = filepath.Clean(targetPath)
	if targetPath == "." || targetPath == "" {
		return "", ErrArtifactPathMissing
	}
```
- `providers/openai_analysis.go` `filePathFromURI` → `return storage.PathFromFileURI(rawURI)` (keep the function; preserve its "unsupported attachment uri scheme" wording only if a test depends on it — otherwise let the sentinel error flow). Confirm `internal/providers` does not already import `internal/storage` under an alias; add the import.
- `providers/modal.go` and `engineer/service.go` `workspacePathFromURI` → delegate to `storage.PathFromFileURI` with their existing fallback behavior for non-URI plain paths (inspect each first: if input may be a bare path, keep `if !strings.HasPrefix(uri, "file://") { return uri }` shortcut).
- Grep `"file://" +` across the repo and convert every producer to `storage.FileURIFromPath` (workspace materializer in `internal/engineer/workspace.go`, engineer2/workspace, chronicler artifacts already go through `LocalStore.Save`).

- [ ] **Step 3: Make workspace tests portable**

- `paths_test.go`: replace the literal `/research/autolab` valid-root cases with a root derived from `t.TempDir()` and assert `layout.Root == filepath.Join(root, "thread-abc", "exp-xyz")`. Keep the invalid cases ("relative root" etc.) literal — but absolute-Unix-path cases used as *valid* roots must come from the helper.
- `agents_test.go:35,56`: same — feed a `t.TempDir()`-derived absolute root (or `filepath.FromSlash` + drive-aware helper) instead of `/research/autolab/...`.
- `snapshot_test.go:60`: wrap the `os.Symlink` call:
```go
	if err := os.Symlink(outsideFile, filepath.Join(workspaceRoot, "outside-link.txt")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks unavailable on this host: %v", err)
		}
		t.Fatalf("symlink outside-link.txt: %v", err)
	}
```

- [ ] **Step 4: Tuned HTTP clients for Anthropic/Gemini**

`anthropic_analysis.go:56-58` and `gemini_analysis.go:56-58`: replace `httpClient: &http.Client{Timeout: timeout}` with `httpClient: newProviderHTTPClient(timeout)` (same package; drop the now-unused `net/http` import only if nothing else uses it).

- [ ] **Step 5: Verify + commit**

Run on Windows: `go test ./internal/storage ./internal/workspace -count=1` → PASS (previously failing). `go test ./internal/providers -run 'TestFilePath|TestAnthropic|TestGemini|TestModal' -count=1` → PASS. `go build ./...` → PASS.
`git commit -m "Make file URI handling and workspace tests cross-platform"`

---

### Task 6: §3.13 — Run DB-backed tests in PR CI

**Files:**
- Modify: `.github/workflows/test.yml` (backend job)

- [ ] **Step 1: Add the postgres service + integration step**

In the `backend` job, add at job level (mirroring `e2e.yml`):
```yaml
    services:
      postgres:
        image: pgvector/pgvector:pg17
        env:
          POSTGRES_USER: lab
          POSTGRES_PASSWORD: lab
          POSTGRES_DB: autolab
        ports:
          - 5432:5432
        options: >-
          --health-cmd "pg_isready -U lab -d autolab"
          --health-interval 5s
          --health-timeout 5s
          --health-retries 20
```
After the `go test ./...` step (and update its trailing comment):
```yaml
      - name: go test (DB integration)
        env:
          AUTOLAB_RUN_DB_INTEGRATION: "1"
          AUTOLAB_TEST_ADMIN_DATABASE_URL: postgres://lab:lab@localhost:5432/postgres?sslmode=disable
        run: go test ./internal/integration ./internal/research ./internal/testdb -count=1
```
(The container's `lab` role is the bootstrap superuser, so `testdb`'s CREATE DATABASE works. The engineer2 opencode smoke remains manual-only — documented in Task 9.)

- [ ] **Step 2: Validate YAML + commit**

Run: `python -c "import yaml,sys; yaml.safe_load(open('.github/workflows/test.yml'))"` (or PowerShell equivalent if PyYAML absent: careful read + `git diff`). Locally prove the exact command works against local Postgres: `AUTOLAB_RUN_DB_INTEGRATION=1 AUTOLAB_TEST_ADMIN_DATABASE_URL=postgres://lab:lab@localhost:5432/postgres?sslmode=disable go test ./internal/integration ./internal/research ./internal/testdb -count=1` → PASS.
`git commit -m "Run database-backed tests in PR CI"`

---

### Task 7: §3.11 — HNSW index + enum single-source guard

**Files:**
- Create: `migrations/000042_memory_hnsw_index.up.sql`, `.down.sql`
- Create: `internal/research/enums.go`
- Test: `internal/testdb/constraint_enums_test.go` (DB-gated, new)

- [ ] **Step 1: HNSW migration**

`migrations/000042_memory_hnsw_index.up.sql`:
```sql
DROP INDEX IF EXISTS idx_memory_chunks_embedding;
CREATE INDEX idx_memory_chunks_embedding
  ON memory_chunks USING hnsw (embedding vector_cosine_ops);
```
`.down.sql`:
```sql
DROP INDEX IF EXISTS idx_memory_chunks_embedding;
CREATE INDEX idx_memory_chunks_embedding
  ON memory_chunks USING ivfflat (embedding vector_cosine_ops);
```

- [ ] **Step 2: Canonical enum lists**

`internal/research/enums.go` — copy the exact 27 workflow kinds from `migrations/000031_engineer_sessions.up.sql:5-33` and the 10 proposal statuses from `migrations/000026_architect_thread_programs.up.sql:33-44`:
```go
package research

// WorkflowRunKinds is the canonical list backing the workflow_runs_workflow_kind_check
// DB constraint. A migration that edits the constraint MUST update this list (and
// vice versa); internal/testdb/constraint_enums_test.go enforces the match.
var WorkflowRunKinds = []string{
	"ingest", "scout", "architect", "architect_thread_plan", "review", "council",
	"engineer_dispatch", "engineer_sync", "engineer_session", "engineer_iteration",
	"critic_review", "chronicler", "manifest_rebuild", "manifest_refresh",
	"discovery_sync", "web_discovery",
	"taste_backtest", "taste_convergence", "taste_internal_consistency",
	"taste_compare", "taste_outcome_backfill", "taste_rollup_refresh",
	"scout_source_scan", "scout_corroborate", "scout_hydrate", "scout_merge",
	"strategic_council",
}

// ProposalStatuses is the canonical list backing proposals_status_check.
var ProposalStatuses = []string{
	"draft", "under_review", "revision_requested", "council_required",
	"human_gate_required", "approved", "rejected", "scheduled", "superseded",
	"cancelled",
}
```

- [ ] **Step 3: DB-gated guard test**

`internal/testdb/constraint_enums_test.go`: open a migrated test DB via the existing harness, fetch `pg_get_constraintdef(oid)` for `workflow_runs_workflow_kind_check` and `proposals_status_check`, extract the quoted literals with `regexp.MustCompile("'([^']+)'")`, and compare as sets against `research.WorkflowRunKinds` / `research.ProposalStatuses` (fail with the symmetric difference). This catches the "an omitted value silently narrows the constraint" failure mode in CI (now that Task 6 runs these tests on every PR).

- [ ] **Step 4: Verify + commit**

Run: `make migrate` against local DB (applies 000041+000042), then the DB-gated test command from Task 6 → PASS. Also re-run `internal/testdb` migrations test.
`git commit -m "Add HNSW memory index and enum constraint guards"`

Deferred sub-items (documented in Task 9, not coded): `taste_scores`/`scout_evidence`/`scout_findings` consolidation (needs a data-model decision), `experiments.status` dual-source (needs a read-vs-write ownership decision), sqlc adoption (tooling decision).

---

### Task 8: §3.14 + §3.15 + §3.16 — Docs, branch refs, config sample

**Files:**
- Modify: `README.md:23`, `docs/archive/spec-feature-parity-audit.md` (banner), `.env.example:43`, `CLAUDE.md` + `AGENTS.md` (migration range 000038 → 000042)

- [ ] **Step 1: README** — replace line 23 with:
```markdown
Alternative: `docker compose up -d` starts `postgres` + `adminer`; then run the backend (`make run`) and frontend (`make web-dev`) in separate terminals.
```

- [ ] **Step 2: Archive banner** — prepend to `docs/archive/spec-feature-parity-audit.md`:
```markdown
> **Archived.** This audit (2026-03-29) predates the engineer2/critic/opencode/taste-rollup work and contains internal inconsistencies (e.g. strategic governance is described as implemented in the matrix but missing in the gaps list). The maintained snapshot is `current-state-findings-2026-06-08.md` at the repo root.
```

- [ ] **Step 3: .env.example** — above `DEFAULT_COMPUTE_PROVIDER=modal` add:
```
# Code default is `mock`; this sample opts into Modal for production-like runs.
```

- [ ] **Step 4: Migration-range doc refs** — update "000001–000038"/"38 migrations" mentions in `CLAUDE.md`, `AGENTS.md`, `README.md` to 000042 (grep `000038|38 migrations|38 sequenced`).

- [ ] **Step 5: Branch refs** — run `git fetch --prune origin` and report the remaining `origin/claude/happy-franklin-*` count. Do NOT delete remote branches (outward-facing destructive action — recommend `git push origin --delete` to the user instead).

- [ ] **Step 6: Commit** — `git commit -m "Fix doc drift and annotate sample compute provider"`

---

### Task 9: Findings doc status updates + full verification

**Files:**
- Modify: `current-state-findings-2026-06-08.md` §3.8–§3.16 (+ §2.6/§2.8 cross-refs where they cite §3.1/§3.8)

- [ ] **Step 1:** Add a `Status: addressed in current hardening pass` block to §3.8 (token validated + per-iteration caps enforced; container isolation + mid-session feedback injection remain deliberate deferrals for trusted internal use), §3.9, §3.10 (note `classifyExperimentFailure` prose-matching for provider summaries remains, now guarded by a round-trip contract test for all engineer2-produced reasons), §3.11 (HNSW + enum guard done; three documented deferrals), §3.12 (file URIs + workspace tests + HTTP clients done; python-dependent tests remain host-env), §3.13 (DB integration in PR CI; engineer2 opencode smoke remains manual), §3.14, §3.15 (pruned refs / recommendation), §3.16. Each block lists the exact verification commands actually run.
- [ ] **Step 2:** Full verification sweep: `go build ./...`, `go vet ./...`, `go test ./... -count=1` (record the known python/Windows failures and confirm they are the pre-existing set), DB-gated suite per Task 6's command. No web changes, so frontend suite is not required; run `cd web && npx vitest run` only if any shared schema was touched (it was not).
- [ ] **Step 3:** Commit — `git commit -m "Record hardening pass status for findings 3.8-3.16"`
