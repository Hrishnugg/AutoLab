#!/usr/bin/env python3
"""Read-only Browser Use worker for AutoLab web discovery."""

from __future__ import annotations

import asyncio
import hashlib
import json
import sys
from asyncio import sleep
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
    if engine == "direct" or query.startswith("http://") or query.startswith("https://"):
        return query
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


def decode_json_string(payload: str) -> Any:
    payload = payload.strip()
    if not payload:
        return []
    return json.loads(payload)


def looks_like_challenge(title: str, body: str) -> bool:
    haystack = f"{title} {body}".lower()
    markers = (
        "captcha",
        "challenge",
        "not a robot",
        "unusual traffic",
        "one last step",
        "solve the challenge",
    )
    return any(marker in haystack for marker in markers)


async def extract_item_from_page(page: Any, request: dict[str, Any], fallback_title: str, rank: int) -> dict[str, Any]:
    summary: str = await page.evaluate(
        """() => {
            const meta = document.querySelector('meta[name="description"]');
            if (meta && meta.content) return meta.content.trim();
            const text = (document.body?.innerText || '').replace(/\\s+/g, ' ').trim();
            return text.slice(0, 600);
        }"""
    )
    title: str = await page.evaluate("() => document.title || ''")
    canonical_url: str = await page.evaluate("() => window.location.href || ''")
    tags: list[str] = []
    if request.get("topic_shard"):
        tags.append(request["topic_shard"])

    return {
        "kind": infer_kind(canonical_url),
        "source": "websearch",
        "external_id": item_external_id(canonical_url),
        "title": title.strip() or fallback_title.strip() or canonical_url,
        "summary": summary.strip(),
        "canonical_url": canonical_url,
        "tags": tags,
        "metadata": {
            "kind": infer_kind(canonical_url),
            "search_engine": request.get("search_engine", "DuckDuckGo"),
            "rank_within_source": rank,
        },
    }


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
        auth_profile_path = Path(auth_profile).expanduser()
        if auth_profile_path.is_file():
            browser_kwargs["storage_state"] = str(auth_profile_path)

    browser = Browser(**browser_kwargs)
    items: list[dict[str, Any]] = []

    try:
        await browser.start()
        target_url = search_url(request.get("search_engine", "DuckDuckGo"), request.get("query", ""))
        search_page = await browser.new_page("about:blank")
        await search_page.goto(target_url)
        await sleep(3)

        search_title: str = await search_page.evaluate("() => document.title || ''")
        search_body: str = await search_page.evaluate(
            "() => (document.body?.innerText || '').replace(/\\s+/g, ' ').trim().slice(0, 1200)"
        )
        if looks_like_challenge(search_title, search_body):
            raise RuntimeError(f"search engine challenge detected for {target_url}")

        if request.get("search_engine", "").strip().lower() == "direct" or target_url.startswith(("http://", "https://")) and target_url == request.get("query", "").strip():
            item = await extract_item_from_page(search_page, request, request.get("query", ""), 1)
            if allowed(item["canonical_url"], allowlist):
                items.append(item)
            return {"items": items[: int(request.get("max_results", len(items)) or len(items))]}

        links_payload = await search_page.evaluate(
            """() => JSON.stringify(Array.from(document.querySelectorAll('a[href]'))
                .map((link) => ({
                  url: link.href || '',
                  title: (link.innerText || link.textContent || '').trim()
                }))
                .filter((entry) => entry.url && entry.title))"""
        )
        links: list[dict[str, str]] = decode_json_string(links_payload)

        max_pages = int(request.get("max_pages", 5) or 5)
        for entry in links:
            url = entry.get("url", "").strip()
            if not url or not allowed(url, allowlist):
                continue

            page = await browser.new_page("about:blank")
            await page.goto(url)
            await sleep(2)
            items.append(await extract_item_from_page(page, request, entry.get("title", "").strip() or url, len(items) + 1))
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
