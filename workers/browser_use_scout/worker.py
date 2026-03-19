#!/usr/bin/env python3
"""Read-only Browser Use worker for AutoLab web discovery."""

from __future__ import annotations

import asyncio
import hashlib
import json
import sys
from pathlib import Path
from typing import Any
from urllib.parse import quote_plus, urlparse


def load_request() -> dict[str, Any]:
    return json.load(sys.stdin)


def load_allowlist(path: str) -> set[str]:
    if not path:
        return set()
    allowlist_path = Path(path)
    if not allowlist_path.exists():
        return set()
    payload = json.loads(allowlist_path.read_text())
    return {entry.strip().lower() for entry in payload.get("allowed_domains", []) if entry.strip()}


def search_url(search_engine: str, query: str) -> str:
    query = query.strip()
    engine = search_engine.strip().lower()
    if engine == "duckduckgo":
        return f"https://duckduckgo.com/?q={quote_plus(query)}"
    if engine == "google":
        return f"https://www.google.com/search?q={quote_plus(query)}"
    return f"https://duckduckgo.com/?q={quote_plus(query)}"


def allowed(url: str, allowlist: set[str]) -> bool:
    if not allowlist:
        return True
    host = urlparse(url).netloc.lower().lstrip("www.")
    return any(host == domain or host.endswith("." + domain) for domain in allowlist)


def infer_kind(url: str) -> str:
    host = urlparse(url).netloc.lower()
    if "github.com" in host:
        return "repo"
    if "huggingface.co" in host:
        return "model"
    return "blog_post"


def item_external_id(url: str) -> str:
    return hashlib.sha256(url.encode("utf-8")).hexdigest()


async def run() -> dict[str, Any]:
    request = load_request()
    allowlist = load_allowlist(request.get("allowlist_profile", ""))

    try:
        from browser_use import Browser  # type: ignore
    except Exception as exc:  # pragma: no cover - runtime dependency
        raise RuntimeError(
            "browser-use is not installed. Install workers/browser_use_scout/requirements.txt and run 'uvx browser-use install'."
        ) from exc

    browser_kwargs: dict[str, Any] = {
        "headless": True,
        "keep_alive": False,
    }
    auth_profile = request.get("auth_profile", "").strip()
    if auth_profile:
        browser_kwargs["storage_state"] = auth_profile

    browser = Browser(**browser_kwargs)
    items: list[dict[str, Any]] = []

    try:
        search_page = await browser.new_page(search_url(request.get("search_engine", "DuckDuckGo"), request.get("query", "")))
        links: list[dict[str, str]] = await search_page.evaluate(
            """() => Array.from(document.querySelectorAll('a[href]'))
                .map((link) => ({
                  url: link.href || '',
                  title: (link.innerText || link.textContent || '').trim()
                }))
                .filter((entry) => entry.url && entry.title)"""
        )

        max_pages = int(request.get("max_pages", 5) or 5)
        for entry in links:
            url = entry.get("url", "").strip()
            if not url or not allowed(url, allowlist):
                continue

            page = await browser.new_page(url)
            summary: str = await page.evaluate(
                """() => {
                    const meta = document.querySelector('meta[name="description"]');
                    if (meta && meta.content) return meta.content.trim();
                    const text = (document.body?.innerText || '').replace(/\\s+/g, ' ').trim();
                    return text.slice(0, 600);
                }"""
            )
            title: str = await page.evaluate("() => document.title || ''")
            tags: list[str] = []
            if request.get("topic_shard"):
                tags.append(request["topic_shard"])

            items.append(
                {
                    "kind": infer_kind(url),
                    "source": "websearch",
                    "external_id": item_external_id(url),
                    "title": title.strip() or entry.get("title", "").strip() or url,
                    "summary": summary.strip(),
                    "canonical_url": url,
                    "tags": tags,
                    "metadata": {
                        "kind": infer_kind(url),
                        "search_engine": request.get("search_engine", "DuckDuckGo"),
                        "rank_within_source": len(items) + 1,
                    },
                }
            )
            if len(items) >= max_pages:
                break
    finally:
        try:
            await browser.stop()
        except Exception:
            pass

    max_results = int(request.get("max_results", len(items)) or len(items))
    return {"items": items[:max_results]}


def main() -> None:
    result = asyncio.run(run())
    json.dump(result, sys.stdout)


if __name__ == "__main__":
    main()
