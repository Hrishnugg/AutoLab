#!/usr/bin/env python3
"""
Reproducible live planning smoke harness for AutoLab HTTP APIs.

Covers:
  ingest -> scout -> architect -> review -> approve -> engineer -> chronicler -> manifest

The harness is designed for local developer runs. It tolerates missing prerequisites
and unavailable features by marking steps as SKIP rather than failing hard.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import time
from dataclasses import dataclass
from typing import Any
from urllib import error as urlerror
from urllib import parse, request


TERMINAL_JOB_STATUSES = {"succeeded", "failed"}


@dataclass
class Step:
    name: str
    status: str
    detail: str


class APIClient:
    def __init__(self, base_url: str, timeout_seconds: float, verbose: bool) -> None:
        self.base_url = base_url.rstrip("/")
        self.timeout_seconds = timeout_seconds
        self.verbose = verbose

    def call(self, method: str, path: str, payload: dict[str, Any] | None = None) -> tuple[int, dict[str, Any]]:
        url = f"{self.base_url}{path}"
        data: bytes | None = None
        headers = {"Accept": "application/json"}
        if payload is not None:
            data = json.dumps(payload).encode("utf-8")
            headers["Content-Type"] = "application/json"

        req = request.Request(url=url, data=data, method=method.upper(), headers=headers)
        try:
            with request.urlopen(req, timeout=self.timeout_seconds) as response:
                raw = response.read().decode("utf-8")
                body = self._decode_json(raw)
                if self.verbose:
                    print(f"[HTTP {response.status}] {method.upper()} {path}")
                return response.status, body
        except urlerror.HTTPError as exc:
            raw = exc.read().decode("utf-8")
            body = self._decode_json(raw)
            if self.verbose:
                print(f"[HTTP {exc.code}] {method.upper()} {path}")
            return exc.code, body
        except urlerror.URLError as exc:
            raise RuntimeError(f"request failed for {method.upper()} {path}: {exc}") from exc

    def call_bytes(self, method: str, path: str) -> tuple[int, bytes]:
        url = f"{self.base_url}{path}"
        req = request.Request(url=url, method=method.upper(), headers={"Accept": "*/*"})
        try:
            with request.urlopen(req, timeout=self.timeout_seconds) as response:
                if self.verbose:
                    print(f"[HTTP {response.status}] {method.upper()} {path}")
                return response.status, response.read()
        except urlerror.HTTPError as exc:
            if self.verbose:
                print(f"[HTTP {exc.code}] {method.upper()} {path}")
            return exc.code, exc.read()
        except urlerror.URLError as exc:
            raise RuntimeError(f"request failed for {method.upper()} {path}: {exc}") from exc

    @staticmethod
    def _decode_json(raw: str) -> dict[str, Any]:
        if not raw.strip():
            return {}
        try:
            parsed = json.loads(raw)
        except json.JSONDecodeError:
            return {"_raw": raw}
        if isinstance(parsed, dict):
            return parsed
        return {"value": parsed}


def is_local_base_url(base_url: str) -> bool:
    parsed = parse.urlparse(base_url)
    host = (parsed.hostname or "").lower()
    return host in {"localhost", "127.0.0.1", "::1"}


def poll_job(client: APIClient, job_id: str, timeout_seconds: int, poll_interval_seconds: float) -> tuple[str, str]:
    deadline = time.time() + timeout_seconds
    while time.time() < deadline:
        status_code, payload = client.call("GET", f"/api/v1/jobs/{job_id}")
        if status_code == 501:
            return "skip", "jobs endpoint not implemented"
        if status_code != 200:
            return "fail", f"job poll returned HTTP {status_code}"

        job = payload.get("job") if isinstance(payload, dict) else None
        if not isinstance(job, dict):
            return "fail", "job poll response missing `job` object"

        job_status = str(job.get("status", "")).strip().lower()
        if job_status in TERMINAL_JOB_STATUSES:
            if job_status == "failed":
                return "fail", f"job failed: {job.get('error', 'unknown_error')}"
            return "ok", "job completed"

        if job_status not in {"queued", "running"}:
            return "fail", f"unexpected job status: {job_status or 'empty'}"

        time.sleep(poll_interval_seconds)

    return "fail", f"job timeout after {timeout_seconds}s"


def run_async_admin_job(
    client: APIClient,
    endpoint: str,
    limit: int,
    timeout_seconds: int,
    poll_interval_seconds: float,
) -> tuple[str, str]:
    status_code, payload = client.call("POST", endpoint, {"limit": limit, "async": True})
    if status_code == 501:
        return "skip", "endpoint not implemented"
    if status_code not in {200, 202}:
        return "fail", f"HTTP {status_code} ({payload.get('error', 'unknown_error')})"

    job = payload.get("job")
    if isinstance(job, dict):
        job_id = str(job.get("id", "")).strip()
        if not job_id:
            return "fail", "missing async job id"
        return poll_job(client, job_id, timeout_seconds, poll_interval_seconds)

    return "ok", "completed without async job handle"


def poll_job_from_payload(
    client: APIClient,
    payload: dict[str, Any],
    timeout_seconds: int,
    poll_interval_seconds: float,
) -> tuple[str, str]:
    job = payload.get("job")
    if not isinstance(job, dict):
        return "ok", "completed without async job handle"
    job_id = str(job.get("id", "")).strip()
    if not job_id:
        return "fail", "missing async job id"
    return poll_job(client, job_id, timeout_seconds, poll_interval_seconds)


def list_items(client: APIClient, path: str, limit: int = 50) -> tuple[str, list[dict[str, Any]], str]:
    status_code, payload = client.call("GET", f"{path}?limit={limit}")
    if status_code == 501:
        return "skip", [], "endpoint not implemented"
    if status_code != 200:
        return "fail", [], f"HTTP {status_code} ({payload.get('error', 'unknown_error')})"
    items = payload.get("items")
    if not isinstance(items, list):
        return "fail", [], "missing `items` array"
    typed_items = [item for item in items if isinstance(item, dict)]
    return "ok", typed_items, f"items={len(typed_items)}"


def summarize(steps: list[Step]) -> int:
    print("\n== Live Planning Smoke Summary ==")
    ok_count = 0
    skip_count = 0
    fail_count = 0
    for step in steps:
        print(f"[{step.status}] {step.name}: {step.detail}")
        if step.status == "OK":
            ok_count += 1
        elif step.status == "SKIP":
            skip_count += 1
        else:
            fail_count += 1

    print(f"\nTotals: ok={ok_count} skip={skip_count} fail={fail_count}")
    return 1 if fail_count > 0 else 0


def main() -> int:
    parser = argparse.ArgumentParser(description="Run a live planning smoke harness against AutoLab HTTP APIs.")
    parser.add_argument(
        "--base-url",
        default=os.environ.get("AUTOLAB_BASE_URL", "http://localhost:8080"),
        help="AutoLab API base URL (default: %(default)s)",
    )
    parser.add_argument("--allow-remote", action="store_true", help="Allow non-local base URL targets.")
    parser.add_argument("--http-timeout-seconds", type=float, default=30.0, help="Per-request timeout.")
    parser.add_argument("--job-timeout-seconds", type=int, default=900, help="Async job poll timeout.")
    parser.add_argument("--poll-interval-seconds", type=float, default=2.0, help="Async job poll interval.")
    parser.add_argument("--ingest-max-results", type=int, default=5, help="ArXiv max results per ingest call.")
    parser.add_argument("--planning-limit", type=int, default=5, help="Limit used for planner/admin run calls.")
    parser.add_argument("--approve-by", default="smoke-harness", help="Approved-by value for proposal approval.")
    parser.add_argument("--verbose", action="store_true", help="Print HTTP call trace.")
    args = parser.parse_args()

    if not args.allow_remote and not is_local_base_url(args.base_url):
        print(
            f"Refusing non-local target without --allow-remote: {args.base_url}",
            file=sys.stderr,
        )
        return 2

    client = APIClient(args.base_url, args.http_timeout_seconds, args.verbose)
    steps: list[Step] = []

    try:
        health_code, health = client.call("GET", "/healthz")
    except RuntimeError as exc:
        steps.append(Step("healthz", "FAIL", str(exc)))
        return summarize(steps)
    if health_code == 200:
        steps.append(Step("healthz", "OK", "service reachable"))
    else:
        steps.append(Step("healthz", "FAIL", f"HTTP {health_code} ({health.get('error', 'unknown_error')})"))
        return summarize(steps)

    ready_code, ready = client.call("GET", "/readyz")
    if ready_code == 200:
        steps.append(Step("readyz", "OK", "service ready"))
    else:
        steps.append(Step("readyz", "FAIL", f"HTTP {ready_code} ({ready.get('error', 'unknown_error')})"))
        return summarize(steps)

    ingest_status, ingest_payload = client.call(
        "POST",
        "/api/v1/admin/ingest/arxiv",
        {"categories": ["cs.AI"], "max_results": args.ingest_max_results},
    )
    if ingest_status == 501:
        steps.append(Step("ingest", "SKIP", "endpoint not implemented"))
    elif ingest_status in {200, 202}:
        persisted = ingest_payload.get("persisted")
        fetched = ingest_payload.get("fetched")
        steps.append(Step("ingest", "OK", f"fetched={fetched} persisted={persisted}"))
    else:
        steps.append(Step("ingest", "FAIL", f"HTTP {ingest_status} ({ingest_payload.get('error', 'unknown_error')})"))

    for name, endpoint in [
        ("scout", "/api/v1/admin/scout/run"),
        ("architect", "/api/v1/admin/architect/run"),
        ("review", "/api/v1/admin/review/run"),
    ]:
        status, detail = run_async_admin_job(
            client,
            endpoint,
            args.planning_limit,
            args.job_timeout_seconds,
            args.poll_interval_seconds,
        )
        if status == "ok":
            steps.append(Step(name, "OK", detail))
        elif status == "skip":
            steps.append(Step(name, "SKIP", detail))
        else:
            steps.append(Step(name, "FAIL", detail))

    proposals_status, proposals, proposals_detail = list_items(client, "/api/v1/proposals", limit=100)
    if proposals_status == "fail":
        steps.append(Step("approve", "FAIL", proposals_detail))
    elif proposals_status == "skip":
        steps.append(Step("approve", "SKIP", proposals_detail))
    else:
        under_review = next((p for p in proposals if str(p.get("status", "")).lower() == "under_review"), None)
        if under_review is None:
            approved_count = sum(1 for p in proposals if str(p.get("status", "")).lower() == "approved")
            if approved_count > 0:
                steps.append(Step("approve", "SKIP", f"no under_review proposals (approved={approved_count})"))
            else:
                steps.append(Step("approve", "SKIP", "no eligible proposals to approve"))
        else:
            proposal_id = str(under_review.get("id", "")).strip()
            if not proposal_id:
                steps.append(Step("approve", "FAIL", "eligible proposal missing id"))
            else:
                approve_status, approve_payload = client.call(
                    "POST",
                    f"/api/v1/admin/proposals/{proposal_id}/approve",
                    {"approved_by": args.approve_by},
                )
                if approve_status == 501:
                    steps.append(Step("approve", "SKIP", "endpoint not implemented"))
                elif approve_status in {200, 202}:
                    steps.append(Step("approve", "OK", f"proposal_id={proposal_id} approved"))
                else:
                    steps.append(
                        Step("approve", "FAIL", f"HTTP {approve_status} ({approve_payload.get('error', 'unknown_error')})")
                    )

    dispatch_status, dispatch_payload = client.call(
        "POST", "/api/v1/admin/engineer/dispatch", {"limit": args.planning_limit}
    )
    if dispatch_status == 501:
        steps.append(Step("engineer.dispatch", "SKIP", "endpoint not implemented"))
    elif dispatch_status in {200, 202}:
        processed = dispatch_payload.get("processed", 0)
        dispatched = dispatch_payload.get("dispatched", 0)
        existing = dispatch_payload.get("existing_experiments", 0)
        if dispatched == 0 and existing == 0:
            steps.append(Step("engineer.dispatch", "SKIP", "no approved proposals to dispatch"))
        else:
            steps.append(
                Step(
                    "engineer.dispatch",
                    "OK",
                    f"processed={processed} dispatched={dispatched} existing={existing}",
                )
            )
    else:
        steps.append(
            Step(
                "engineer.dispatch",
                "FAIL",
                f"HTTP {dispatch_status} ({dispatch_payload.get('error', 'unknown_error')})",
            )
        )

    sync_status, sync_payload = client.call("POST", "/api/v1/admin/engineer/sync", {"limit": args.planning_limit})
    if sync_status == 501:
        steps.append(Step("engineer.sync", "SKIP", "endpoint not implemented"))
    elif sync_status in {200, 202}:
        processed = int(sync_payload.get("processed", 0) or 0)
        succeeded = int(sync_payload.get("succeeded", 0) or 0)
        failed = int(sync_payload.get("failed", 0) or 0)
        running = int(sync_payload.get("running", 0) or 0)
        cancelled = int(sync_payload.get("cancelled", 0) or 0)
        if processed == 0:
            steps.append(Step("engineer.sync", "SKIP", "no active or pending runs to sync"))
        elif failed > 0:
            steps.append(
                Step(
                    "engineer.sync",
                    "FAIL",
                    f"processed={processed} succeeded={succeeded} failed={failed} running={running} cancelled={cancelled}",
                )
            )
        else:
            steps.append(
                Step(
                    "engineer.sync",
                    "OK",
                    f"processed={processed} succeeded={succeeded} failed={failed} running={running} cancelled={cancelled}",
                )
            )
    else:
        steps.append(Step("engineer.sync", "FAIL", f"HTTP {sync_status} ({sync_payload.get('error', 'unknown_error')})"))

    chronicler_status, chronicler_payload = client.call(
        "POST", "/api/v1/admin/chronicler/run", {"limit": args.planning_limit}
    )
    if chronicler_status == 501:
        steps.append(Step("chronicler", "SKIP", "endpoint not implemented"))
    elif chronicler_status in {200, 202}:
        processed = chronicler_payload.get("processed", 0)
        published = chronicler_payload.get("published", 0)
        existing = chronicler_payload.get("existing_reports", 0)
        if processed == 0:
            steps.append(Step("chronicler", "SKIP", "no succeeded experiments eligible for reports"))
        else:
            steps.append(
                Step(
                    "chronicler",
                    "OK",
                    f"processed={processed} published={published} existing={existing}",
                )
            )
    else:
        steps.append(
            Step("chronicler", "FAIL", f"HTTP {chronicler_status} ({chronicler_payload.get('error', 'unknown_error')})")
        )

    manifest_status, manifest_payload = client.call("POST", "/api/v1/admin/manifests/rebuild", {"scope": "global"})
    if manifest_status == 501:
        steps.append(Step("manifest.rebuild", "SKIP", "endpoint not implemented"))
    elif manifest_status in {200, 202}:
        published = bool(manifest_payload.get("published"))
        if published:
            manifest = manifest_payload.get("manifest") or {}
            version = manifest.get("version", "?") if isinstance(manifest, dict) else "?"
            steps.append(Step("manifest.rebuild", "OK", f"published=true version={version}"))
        else:
            steps.append(Step("manifest.rebuild", "SKIP", "published=false (no report/discovery content)"))
    else:
        steps.append(
            Step(
                "manifest.rebuild",
                "FAIL",
                f"HTTP {manifest_status} ({manifest_payload.get('error', 'unknown_error')})",
            )
        )

    current_manifest_status, current_manifest_payload = client.call("GET", "/api/v1/manifests/current")
    if current_manifest_status == 501:
        steps.append(Step("manifest.current", "SKIP", "endpoint not implemented"))
    elif current_manifest_status != 200:
        steps.append(
            Step(
                "manifest.current",
                "FAIL",
                f"HTTP {current_manifest_status} ({current_manifest_payload.get('error', 'unknown_error')})",
            )
        )
    else:
        current_manifest = current_manifest_payload.get("manifest")
        if isinstance(current_manifest, dict):
            steps.append(
                Step(
                    "manifest.current",
                    "OK",
                    f"id={current_manifest.get('id', '?')} version={current_manifest.get('version', '?')}",
                )
            )
        else:
            steps.append(Step("manifest.current", "SKIP", "no published manifest yet"))

    overview_status, overview_payload = client.call("GET", "/api/v1/control-plane/overview")
    if overview_status == 501:
        steps.append(Step("operator.overview", "SKIP", "endpoint not implemented"))
    elif overview_status != 200:
        steps.append(
            Step("operator.overview", "FAIL", f"HTTP {overview_status} ({overview_payload.get('error', 'unknown_error')})")
        )
    else:
        overview = overview_payload.get("overview")
        if isinstance(overview, dict):
            experiments = overview.get("experiments") or {}
            active_runs = experiments.get("active_runs", "?") if isinstance(experiments, dict) else "?"
            steps.append(Step("operator.overview", "OK", f"active_runs={active_runs}"))
        else:
            steps.append(Step("operator.overview", "FAIL", "missing overview object"))

    jobs_status, jobs_items, jobs_detail = list_items(client, "/api/v1/jobs", limit=25)
    if jobs_status == "ok":
        steps.append(Step("operator.jobs", "OK", jobs_detail))
    elif jobs_status == "skip":
        steps.append(Step("operator.jobs", "SKIP", jobs_detail))
    else:
        steps.append(Step("operator.jobs", "FAIL", jobs_detail))

    prompt_versions_status, prompt_versions, prompt_versions_detail = list_items(
        client, "/api/v1/prompt-versions", limit=25
    )
    if prompt_versions_status == "ok":
        steps.append(Step("operator.prompt-versions", "OK", prompt_versions_detail))
    elif prompt_versions_status == "skip":
        steps.append(Step("operator.prompt-versions", "SKIP", prompt_versions_detail))
    else:
        steps.append(Step("operator.prompt-versions", "FAIL", prompt_versions_detail))

    llm_runs_status, llm_runs, llm_runs_detail = list_items(client, "/api/v1/llm-runs", limit=25)
    if llm_runs_status == "ok":
        steps.append(Step("operator.llm-runs", "OK", llm_runs_detail))
        if llm_runs:
            llm_run_id = str(llm_runs[0].get("id", "")).strip()
            if llm_run_id:
                llm_detail_status, llm_detail_payload = client.call("GET", f"/api/v1/llm-runs/{llm_run_id}")
                if llm_detail_status == 200:
                    steps.append(Step("operator.llm-run-detail", "OK", f"id={llm_run_id}"))
                elif llm_detail_status == 501:
                    steps.append(Step("operator.llm-run-detail", "SKIP", "endpoint not implemented"))
                else:
                    steps.append(
                        Step(
                            "operator.llm-run-detail",
                            "FAIL",
                            f"HTTP {llm_detail_status} ({llm_detail_payload.get('error', 'unknown_error')})",
                        )
                    )
    elif llm_runs_status == "skip":
        steps.append(Step("operator.llm-runs", "SKIP", llm_runs_detail))
    else:
        steps.append(Step("operator.llm-runs", "FAIL", llm_runs_detail))

    artifacts_status, artifacts, artifacts_detail = list_items(client, "/api/v1/artifacts", limit=25)
    if artifacts_status == "ok":
        steps.append(Step("operator.artifacts", "OK", artifacts_detail))
        if artifacts:
            artifact_id = str(artifacts[0].get("id", "")).strip()
            if artifact_id:
                artifact_detail_status, artifact_detail_payload = client.call("GET", f"/api/v1/artifacts/{artifact_id}")
                if artifact_detail_status == 200:
                    steps.append(Step("operator.artifact-detail", "OK", f"id={artifact_id}"))
                elif artifact_detail_status == 501:
                    steps.append(Step("operator.artifact-detail", "SKIP", "endpoint not implemented"))
                else:
                    steps.append(
                        Step(
                            "operator.artifact-detail",
                            "FAIL",
                            f"HTTP {artifact_detail_status} ({artifact_detail_payload.get('error', 'unknown_error')})",
                        )
                    )

                artifact_content_status, artifact_content_body = client.call_bytes(
                    "GET", f"/api/v1/artifacts/{artifact_id}/content"
                )
                if artifact_content_status == 200 and artifact_content_body:
                    steps.append(Step("operator.artifact-content", "OK", f"bytes={len(artifact_content_body)}"))
                elif artifact_content_status == 501:
                    steps.append(Step("operator.artifact-content", "SKIP", "endpoint not implemented"))
                else:
                    steps.append(Step("operator.artifact-content", "FAIL", f"HTTP {artifact_content_status}"))
    elif artifacts_status == "skip":
        steps.append(Step("operator.artifacts", "SKIP", artifacts_detail))
    else:
        steps.append(Step("operator.artifacts", "FAIL", artifacts_detail))

    threads_status, threads, threads_detail = list_items(client, "/api/v1/threads", limit=10)
    if threads_status == "ok" and threads:
        first_thread = threads[0]
        thread_id = str(first_thread.get("id", "")).strip()
        allocation = first_thread.get("allocation") if isinstance(first_thread, dict) else None
        if thread_id and isinstance(allocation, dict):
            override_status, override_payload = client.call(
                "PUT",
                f"/api/v1/admin/allocations/threads/{thread_id}/override",
                {
                    "portfolio_tier": allocation.get("portfolio_tier", "core"),
                    "queue_priority": int(allocation.get("queue_priority", 50) or 50) + 1,
                    "dispatch_policy": "hold",
                    "target_budget_cents": int(allocation.get("target_budget_cents", 0) or 0),
                    "max_parallel_experiments": int(allocation.get("max_parallel_experiments", 1) or 1),
                    "rationale": "live smoke operator override",
                    "updated_by": args.approve_by,
                },
            )
            if override_status in {200, 202}:
                steps.append(Step("operator.thread-override", "OK", f"thread_id={thread_id}"))
                clear_status, clear_payload = client.call(
                    "DELETE", f"/api/v1/admin/allocations/threads/{thread_id}/override"
                )
                if clear_status in {200, 202}:
                    steps.append(Step("operator.thread-override-clear", "OK", f"thread_id={thread_id}"))
                elif clear_status == 501:
                    steps.append(Step("operator.thread-override-clear", "SKIP", "endpoint not implemented"))
                else:
                    steps.append(
                        Step(
                            "operator.thread-override-clear",
                            "FAIL",
                            f"HTTP {clear_status} ({clear_payload.get('error', 'unknown_error')})",
                        )
                    )

                replan_status, replan_payload = client.call("POST", f"/api/v1/admin/threads/{thread_id}/replan")
                if replan_status in {200, 202}:
                    job_status, job_detail = poll_job_from_payload(
                        client, replan_payload, args.job_timeout_seconds, args.poll_interval_seconds
                    )
                    if job_status == "ok":
                        steps.append(Step("operator.thread-replan", "OK", job_detail))
                    elif job_status == "skip":
                        steps.append(Step("operator.thread-replan", "SKIP", job_detail))
                    else:
                        steps.append(Step("operator.thread-replan", "FAIL", job_detail))
                elif replan_status == 501:
                    steps.append(Step("operator.thread-replan", "SKIP", "endpoint not implemented"))
                else:
                    steps.append(
                        Step(
                            "operator.thread-replan",
                            "FAIL",
                            f"HTTP {replan_status} ({replan_payload.get('error', 'unknown_error')})",
                        )
                    )
        else:
            steps.append(Step("operator.thread-controls", "SKIP", "thread list missing id or allocation"))
    elif threads_status == "ok":
        steps.append(Step("operator.thread-controls", "SKIP", "no threads available"))
    elif threads_status == "skip":
        steps.append(Step("operator.thread-controls", "SKIP", threads_detail))
    else:
        steps.append(Step("operator.thread-controls", "FAIL", threads_detail))

    experiments_status, experiments, experiments_detail = list_items(client, "/api/v1/experiments", limit=10)
    if experiments_status == "ok" and experiments:
        first_experiment = experiments[0]
        experiment_id = str(first_experiment.get("id", "")).strip()
        if experiment_id:
            rerun_status, rerun_payload = client.call("POST", f"/api/v1/experiments/{experiment_id}/rerun")
            if rerun_status in {200, 202}:
                steps.append(Step("operator.experiment-rerun", "OK", f"experiment_id={experiment_id}"))
                pause_status, pause_payload = client.call("POST", f"/api/v1/experiments/{experiment_id}/pause")
                if pause_status in {200, 202}:
                    steps.append(Step("operator.experiment-pause", "OK", f"experiment_id={experiment_id}"))
                elif pause_status == 409:
                    steps.append(
                        Step(
                            "operator.experiment-pause",
                            "SKIP",
                            pause_payload.get("error", "pause_conflict"),
                        )
                    )
                elif pause_status == 501:
                    steps.append(Step("operator.experiment-pause", "SKIP", "endpoint not implemented"))
                else:
                    steps.append(
                        Step(
                            "operator.experiment-pause",
                            "FAIL",
                            f"HTTP {pause_status} ({pause_payload.get('error', 'unknown_error')})",
                        )
                    )

                sync_status, sync_payload = client.call(
                    "POST", "/api/v1/admin/engineer/sync", {"limit": args.planning_limit}
                )
                if sync_status in {200, 202}:
                    processed = int(sync_payload.get("processed", 0) or 0)
                    steps.append(Step("operator.experiment-sync", "OK", f"processed={processed}"))
                elif sync_status == 501:
                    steps.append(Step("operator.experiment-sync", "SKIP", "endpoint not implemented"))
                else:
                    steps.append(
                        Step(
                            "operator.experiment-sync",
                            "FAIL",
                            f"HTTP {sync_status} ({sync_payload.get('error', 'unknown_error')})",
                        )
                    )
            elif rerun_status == 409:
                steps.append(Step("operator.experiment-rerun", "SKIP", rerun_payload.get("error", "conflict")))
            elif rerun_status == 501:
                steps.append(Step("operator.experiment-rerun", "SKIP", "endpoint not implemented"))
            else:
                steps.append(
                    Step(
                        "operator.experiment-rerun",
                        "FAIL",
                        f"HTTP {rerun_status} ({rerun_payload.get('error', 'unknown_error')})",
                    )
                )
        else:
            steps.append(Step("operator.experiment-controls", "SKIP", "experiment list missing id"))
    elif experiments_status == "ok":
        steps.append(Step("operator.experiment-controls", "SKIP", "no experiments available"))
    elif experiments_status == "skip":
        steps.append(Step("operator.experiment-controls", "SKIP", experiments_detail))
    else:
        steps.append(Step("operator.experiment-controls", "FAIL", experiments_detail))

    audit_status, audit_items, audit_detail = list_items(client, "/api/v1/audit-events", limit=25)
    if audit_status == "ok":
        steps.append(Step("operator.audit-events", "OK", f"{audit_detail}"))
    elif audit_status == "skip":
        steps.append(Step("operator.audit-events", "SKIP", audit_detail))
    else:
        steps.append(Step("operator.audit-events", "FAIL", audit_detail))

    return summarize(steps)


if __name__ == "__main__":
    sys.exit(main())
