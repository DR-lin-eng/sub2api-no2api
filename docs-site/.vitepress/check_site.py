"""Validate the final VitePress HTML, including clean URLs, fragments and DocShot sizes."""

import argparse
import json
import os
import re
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urljoin, urlsplit

SITE = Path(__file__).resolve().parents[1]


class Page(HTMLParser):
    def __init__(self, path):
        super().__init__()
        self.ids = set()
        self.links = []
        self.feed(path.read_text(encoding="utf-8"))
        self.close()

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if attrs.get("id"):
            self.ids.add(attrs["id"])
        if tag in ("a", "link", "use") and attrs.get("href"):
            self.links.append((tag, attrs["href"], attrs))
        if tag in ("img", "script", "source") and attrs.get("src"):
            self.links.append((tag, attrs["src"], attrs))


def webp_size(path):
    # WebP stores its dimensions differently in extended, lossy and lossless files.
    with path.open("rb") as fp:
        header = fp.read(30)
    if len(header) == 30 and header[:4] == b"RIFF" and header[8:12] == b"WEBP":
        kind = header[12:16]
        if kind == b"VP8X":
            return tuple(1 + int.from_bytes(header[i:i + 3], "little") for i in (24, 27))
        if kind == b"VP8 " and header[23:26] == bytes.fromhex("9d012a"):
            return tuple(int.from_bytes(header[i:i + 2], "little") & 0x3FFF for i in (26, 28))
        if kind == b"VP8L" and header[20] == 0x2F:
            bits = int.from_bytes(header[21:25], "little")
            return (bits & 0x3FFF) + 1, ((bits >> 14) & 0x3FFF) + 1
    raise ValueError(f"unrecognized WebP header: {path}")


def check_inventory(project):
    """Compare the published menus and API tables with this checkout, not a saved route list."""
    router = (project / "frontend/src/core/routes/index.ts").read_text(encoding="utf-8")
    gateway = (project / "backend/internal/transport/http/server/routes/gateway.go").read_text(encoding="utf-8")
    directory = (SITE / "guide/directory.md").read_text(encoding="utf-8")
    # Match top-level Vue routes and aliases, excluding navigation guard calls and the 404 catch-all.
    routes = set(re.findall(r"""^    (?:path|alias):\s*['"](/[^'"]*)['"]""", router, re.M))
    routes.discard("/:pathMatch(.*)*")
    entries = set(re.findall(r"`(/[^\n`]*)`", directory))
    missing = sorted(routes - entries)

    # The batch endpoint table is intentionally kept with its task lifecycle.
    api = "\n".join((SITE / "api" / name).read_text(encoding="utf-8")
                    for name in ("index.md", "images-batch.md"))
    documented = set()
    for verbs, cell in re.findall(r"^\| ([A-Z、]+) \| ([^|]+) \|", api, re.M):
        for path in re.findall(r"`([^`]+)`", cell):
            for verb in verbs.split("、"):
                documented.add((verb, re.sub(r"\{\w+\}", "{}", path.split("?")[0])))

    # Canonical v1, v1beta and Ark registrations. Root aliases are described separately.
    prefixes = dict(re.findall(r'(\w+) := r.Group\("(/v1(?:beta)?)"\)', gateway))
    registered = set()
    for group, verb, ark, suffix in re.findall(
        r'^\s*(\w+)\.(GET|POST|PATCH|PUT|DELETE)\((prefix\+)?"([^"]+)"', gateway, re.M
    ):
        if ark:
            path = "/api/v3" + suffix
        elif group in prefixes:
            path = prefixes[group] + suffix
        elif group == "r" and suffix.startswith(("/v1/", "/v1beta/", "/api/v3/")):
            path = suffix
        else:
            continue
        # Wildcard routes dispatch named actions. Check a representative action of each.
        path = path.replace("/*modelAction", "/{}:generateContent").replace("/*subpath", "/compact")
        registered.add((verb, re.sub(r"/:\w+", "/{}", path)))
    missing.extend(f"{verb} {path}" for verb, path in sorted(registered - documented))
    if not routes or not registered or not prefixes:
        raise SystemExit("Could not identify application routes. Check the route declaration format.")
    if missing:
        raise SystemExit("Missing in the feature directory or API tables:\n" + "\n".join(missing))
    print(f"Inventory: {len(routes)} browser paths and aliases, {len(registered)} primary gateway registrations")


def check(dist, base):
    pages = {p.relative_to(dist).as_posix(): Page(p) for p in dist.rglob("*.html")}
    if "index.html" not in pages or "404.html" not in pages:
        raise SystemExit(f"Missing home or 404 page in {dist}")
    manifest = json.loads((dist / "hashmap.json").read_text(encoding="utf-8"))
    errors = set()
    images = {}
    paths = {}
    anchors = 0
    graph = {name: set() for name in pages}

    for name, page in pages.items():
        url = "https://docs.invalid" + base + name
        if name.endswith("index.html"):
            url = url[:-len("index.html")]
        for tag, href, attrs in page.links:
            link = urlsplit(urljoin(url, href))
            if link.netloc != "docs.invalid":
                continue
            if not link.path.startswith(base):
                errors.add(f"{name}: outside {base} -> {href}")
                continue
            rel = unquote(link.path[len(base):])
            target = rel + "index.html" if not rel or rel.endswith("/") else rel
            if target + ".html" in pages:
                target += ".html"
            if target not in paths:
                paths[target] = (dist / target).is_file()
            if not paths[target]:
                errors.add(f"{name}: missing target -> {href}")
                continue
            if target in pages and tag == "a":
                graph[name].add(target)
            if link.fragment:
                fragment = unquote(link.fragment)
                anchors += 1
                if target in pages and fragment not in pages[target].ids:
                    errors.add(f"{name}: missing heading -> {href}")
                if tag == "use" and target.endswith(".svg"):
                    svg = (dist / target).read_text(encoding="utf-8")
                    if f'id="{fragment}"' not in svg:
                        errors.add(f"{name}: missing icon -> {href}")
            if tag == "img" and target.startswith("manual/") and target.endswith(".webp"):
                if target not in images:
                    images[target] = webp_size(dist / target)
                if not attrs.get("alt", "").strip():
                    errors.add(f"{name}: missing caption -> {href}")
                # The dialog contains a second full-size copy with no intrinsic dimensions.
                if "width" in attrs or "height" in attrs or "decoding" in attrs:
                    actual = (attrs.get("width"), attrs.get("height"))
                    expected = tuple(map(str, images[target]))
                    if actual != expected:
                        errors.add(f"{name}: {target} has {actual}, expected {expected}")

    visited = set()
    pending = ["index.html"]
    while pending:
        current = pending.pop()
        if current in visited:
            continue
        visited.add(current)
        pending.extend(graph[current] - visited)
    for name in set(pages) - visited - {"404.html"}:
        errors.add(f"{name}: unreachable from the home page")
    if len(pages) != len(manifest) + 1:
        errors.add("The page count differs from the VitePress manifest plus 404.html")
    print(f"{base}  {len(visited)} reachable pages, {len(images)} screenshots, "
          f"{anchors} fragment references, {len(paths)} internal targets")
    if errors:
        raise SystemExit("\n".join(sorted(errors)))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dist", type=Path, nargs="?", default=SITE / ".vitepress" / "dist")
    parser.add_argument("--base", default=os.environ.get("DOCS_BASE", "/"))
    parser.add_argument("--project", type=Path, help="Optionally check route coverage against a full checkout")
    args = parser.parse_args()
    prefix = args.base.strip().strip("/")
    check(args.dist.resolve(), f"/{prefix}/" if prefix else "/")
    if args.project:
        check_inventory(args.project)
