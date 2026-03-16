from __future__ import annotations

import json
from pathlib import Path


def load_spec(workspace: Path) -> dict:
    spec_path = workspace / "inputs" / "spec.json"
    return json.loads(spec_path.read_text())


def main() -> None:
    workspace = Path.cwd()
    outputs_dir = workspace / "outputs"
    outputs_dir.mkdir(parents=True, exist_ok=True)

    spec = load_spec(workspace)
    compute_estimate = spec.get("compute_estimate", {}) or {}
    tier = str(compute_estimate.get("tier", "medium")).lower()

    base_score = {
        "small": 0.71,
        "medium": 0.76,
        "large": 0.81,
    }.get(tier, 0.74)

    metrics = {
        "primary_metric": round(base_score, 3),
        "validation_loss": round(1.0 - base_score / 2.0, 3),
        "reproduction_gap": round(0.12 if tier == "large" else 0.08, 3),
    }

    run_summary = {
        "status": "succeeded",
        "summary": (
            f"Executed paper_reproduction_v1 for proposal {spec.get('proposal_id')} "
            f"with hypothesis: {spec.get('hypothesis', '')}"
        ),
        "template_name": "paper_reproduction_v1",
    }

    artifacts_manifest = {
        "required_outputs": [
            "run_summary.json",
            "metrics.json",
            "artifacts_manifest.json",
            "eval_log.json",
        ],
        "workspace_files": [
            "inputs/spec.json",
            "outputs/run_summary.json",
            "outputs/metrics.json",
            "outputs/artifacts_manifest.json",
            "outputs/eval_log.json",
        ],
    }

    eval_log = {
        "notes": "Deterministic template run completed successfully.",
        "proposal_id": spec.get("proposal_id"),
        "metrics": metrics,
    }

    (outputs_dir / "run_summary.json").write_text(json.dumps(run_summary, indent=2))
    (outputs_dir / "metrics.json").write_text(json.dumps(metrics, indent=2))
    (outputs_dir / "artifacts_manifest.json").write_text(json.dumps(artifacts_manifest, indent=2))
    (outputs_dir / "eval_log.json").write_text(json.dumps(eval_log, indent=2))

    print(run_summary["summary"], flush=True)


if __name__ == "__main__":
    main()
