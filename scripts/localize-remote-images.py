#!/usr/bin/env python3
"""Download external prompt-library and inspiration images onto this server.

The JSON files in web/dist keep the upstream source URLs.  This script copies
the bytes into <web-root>/remote-images and rewrites the deployed JSON to local
paths, so visitors never have to reach GitHub, Twitter, YouMind or Goodcase.

Run after every frontend deploy:

    python3 localize-remote-images.py --root /opt/yingce/web

It is idempotent: an existing non-empty target file is reused.  Failed URLs
stay unchanged and are written to <web-root>/remote-images/failures.json.
"""

from __future__ import annotations

import argparse
import concurrent.futures
import hashlib
import json
import os
import re
import shutil
import sys
import tempfile
import time
import urllib.parse
import urllib.request
from datetime import datetime
from pathlib import Path

USER_AGENT = (
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) "
    "AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"
)
MAX_BYTES = 12 * 1024 * 1024
TIMEOUT = 35
RETRIES = 3
WORKERS = 10
IMAGE_EXTENSIONS = {".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".bmp"}
CONTENT_TYPE_EXT = {
    "image/jpeg": ".jpg",
    "image/png": ".png",
    "image/webp": ".webp",
    "image/gif": ".gif",
    "image/avif": ".avif",
    "image/bmp": ".bmp",
}


def is_image_bytes(data: bytes) -> bool:
    if data.startswith(b"\xff\xd8\xff"):
        return True
    if data.startswith(b"\x89PNG\r\n\x1a\n"):
        return True
    if data.startswith(b"GIF87a") or data.startswith(b"GIF89a"):
        return True
    if data.startswith(b"RIFF") and data[8:12] == b"WEBP":
        return True
    if data[4:12] in (b"ftypavif", b"ftypavis"):
        return True
    if data.startswith(b"BM"):
        return True
    return False


def ext_for(url: str, content_type: str, data: bytes) -> str:
    path_ext = Path(urllib.parse.urlparse(url).path).suffix.lower()
    if path_ext in IMAGE_EXTENSIONS:
        return ".jpg" if path_ext == ".jpeg" else path_ext
    mapped = CONTENT_TYPE_EXT.get(content_type.split(";", 1)[0].strip().lower())
    if mapped:
        return mapped
    if data.startswith(b"\xff\xd8\xff"):
        return ".jpg"
    if data.startswith(b"\x89PNG"):
        return ".png"
    if data.startswith(b"RIFF") and data[8:12] == b"WEBP":
        return ".webp"
    if data.startswith(b"GIF8"):
        return ".gif"
    return ".img"


def referer_for(url: str) -> str:
    host = (urllib.parse.urlparse(url).hostname or "").lower()
    if "twimg.com" in host or host in {"x.com", "twitter.com"}:
        return "https://x.com/"
    if "haohaoxue.com" in host:
        return "https://www.haohaoxue.com/"
    if "youmind.com" in host:
        return "https://youmind.com/"
    return f"https://{host}/" if host else "https://canvas.isaint.cc/"


def fetch(url: str) -> tuple[bytes, str]:
    last_error: Exception | None = None
    for attempt in range(RETRIES):
        try:
            request = urllib.request.Request(
                url,
                headers={
                    "User-Agent": USER_AGENT,
                    "Accept": "image/avif,image/webp,image/apng,image/*,*/*;q=0.8",
                    "Referer": referer_for(url),
                },
            )
            with urllib.request.urlopen(request, timeout=TIMEOUT) as response:
                content_type = response.headers.get("Content-Type", "")
                data = response.read(MAX_BYTES + 1)
                if len(data) > MAX_BYTES:
                    raise ValueError(f"image too large (> {MAX_BYTES} bytes)")
                if not is_image_bytes(data):
                    snippet = data[:80].decode("utf-8", "replace").replace("\n", " ")
                    raise ValueError(f"not an image: {content_type!r} {snippet!r}")
                return data, content_type
        except Exception as error:  # noqa: BLE001 - retry all transient failures
            last_error = error
            if attempt + 1 < RETRIES:
                time.sleep(1.5 * (attempt + 1))
    raise RuntimeError(str(last_error))


def iter_items(node):
    if isinstance(node, list):
        for item in node:
            if isinstance(item, dict):
                yield item
    elif isinstance(node, dict):
        entries = node.get("entries")
        if isinstance(entries, list):
            for item in entries:
                if isinstance(item, dict):
                    yield item


def collect(root: Path):
    """Return (json_files, url -> list of (item, field, kind))."""
    json_files: list[Path] = []
    jobs: dict[str, list[tuple[dict, str, str]]] = {}

    prompt_dir = root / "prompt-library"
    if prompt_dir.is_dir():
        for path in sorted(prompt_dir.glob("*.json")):
            if path.name == "index.json":
                continue
            try:
                payload = json.loads(path.read_text(encoding="utf-8"))
            except Exception as error:  # noqa: BLE001
                print(f"skip unreadable {path}: {error}", file=sys.stderr)
                continue
            json_files.append(path)
            for item in iter_items(payload):
                value = item.get("coverUrl")
                if isinstance(value, str) and value.startswith(("http://", "https://")):
                    jobs.setdefault(value, []).append((item, "coverUrl", "prompt"))

    inspiration_dir = root / "inspirations"
    if inspiration_dir.is_dir():
        for path in sorted(inspiration_dir.glob("*.json")):
            if path.name == "manifest.json":
                continue
            try:
                payload = json.loads(path.read_text(encoding="utf-8"))
            except Exception as error:  # noqa: BLE001
                print(f"skip unreadable {path}: {error}", file=sys.stderr)
                continue
            json_files.append(path)
            for item in iter_items(payload):
                value = item.get("image")
                if isinstance(value, str) and value.startswith(("http://", "https://")):
                    jobs.setdefault(value, []).append((item, "image", "inspiration"))

    return json_files, jobs


def local_path_for(cache_dir: Path, url: str) -> Path:
    digest = hashlib.sha1(url.encode("utf-8")).hexdigest()[:24]
    for existing in cache_dir.glob(digest + ".*"):
        if existing.is_file() and existing.stat().st_size > 0:
            return existing
    return cache_dir / (digest + ".img")


def download_one(cache_dir: Path, url: str) -> tuple[str, str | None]:
    digest = hashlib.sha1(url.encode("utf-8")).hexdigest()[:24]
    for existing in cache_dir.glob(digest + ".*"):
        if existing.is_file() and existing.stat().st_size > 0:
            return "/remote-images/" + existing.name, None
    try:
        data, content_type = fetch(url)
        extension = ext_for(url, content_type, data)
        target = cache_dir / (digest + extension)
        fd, temp_name = tempfile.mkstemp(prefix=digest + ".", dir=str(cache_dir))
        try:
            with os.fdopen(fd, "wb") as handle:
                handle.write(data)
            os.replace(temp_name, target)
            os.chmod(target, 0o644)
        finally:
            if os.path.exists(temp_name):
                os.unlink(temp_name)
        return "/remote-images/" + target.name, None
    except Exception as error:  # noqa: BLE001
        return url, str(error)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", default="/opt/yingce/web")
    parser.add_argument("--workers", type=int, default=WORKERS)
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()

    root = Path(args.root).resolve()
    cache_dir = root / "remote-images"
    cache_dir.mkdir(parents=True, exist_ok=True)

    json_files, jobs = collect(root)
    print(f"json files: {len(json_files)}; unique external images: {len(jobs)}")
    if args.dry_run:
        for url in sorted(jobs)[:40]:
            print(url)
        return 0
    if not jobs:
        print("nothing to localize")
        return 0

    results: dict[str, tuple[str, str | None]] = {}
    failures: dict[str, str] = {}
    started = time.time()
    with concurrent.futures.ThreadPoolExecutor(max_workers=max(1, args.workers)) as pool:
        future_map = {pool.submit(download_one, cache_dir, url): url for url in jobs}
        for index, future in enumerate(concurrent.futures.as_completed(future_map), 1):
            url = future_map[future]
            local_url, error = future.result()
            results[url] = (local_url, error)
            if error:
                failures[url] = error
            if index % 100 == 0 or index == len(future_map):
                print(f"downloaded {index}/{len(future_map)}; failures {len(failures)}")

    changed = 0
    updated: list[tuple[Path, dict]] = []
    for path in json_files:
        payload = json.loads(path.read_text(encoding="utf-8"))
        file_changed = False
        for item in iter_items(payload):
            for field in ("coverUrl", "image"):
                value = item.get(field)
                if isinstance(value, str) and value in results and results[value][1] is None:
                    item[field] = results[value][0]
                    changed += 1
                    file_changed = True
        if file_changed:
            updated.append((path, payload))

    if updated:
        # 备份放在 web 根目录之外，避免被部署覆盖或通过 HTTP 访问
        stamp = datetime.now().strftime("%Y%m%d-%H%M%S")
        backup_dir = root.parent / "backups" / f"image-localize-{stamp}"
        backup_dir.mkdir(parents=True, exist_ok=True)
        for path, payload in updated:
            shutil.copy2(path, backup_dir / path.name)
            temporary = path.with_suffix(path.suffix + ".tmp")
            temporary.write_text(
                json.dumps(payload, ensure_ascii=False, separators=(",", ":")),
                encoding="utf-8",
            )
            os.replace(temporary, path)
            os.chmod(path, 0o644)

    (cache_dir / "failures.json").write_text(
        json.dumps(failures, ensure_ascii=False, indent=2),
        encoding="utf-8",
    )
    print(
        f"done in {time.time() - started:.1f}s; rewritten fields: {changed}; "
        f"failures: {len(failures)}; cache: {cache_dir}"
    )
    return 0 if not failures else 2


if __name__ == "__main__":
    raise SystemExit(main())
