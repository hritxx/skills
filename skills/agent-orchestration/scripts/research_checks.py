#!/usr/bin/env python3
"""Mechanical checks on a research worker's output. Python 3.8+ stdlib, plus curl on PATH.

  research_checks.py links  <lane-dir> [--window START END] [--required title,url,...]
      Fetch every cited URL in the lane's *.md and *.jsonl files; list dead links, numeric claims
      without both an evidence label and a URL, and malformed or out-of-window candidate rows.
      Writes <lane-dir>/VERIFY.md. Exit 1 when anything needs fixing.

  research_checks.py dates  <rows.jsonl> [--url-field url] [--date-field published_at] [--window START END]
      Fetch each row's page and read the page's own publication date. Writes <rows>.dates.json.
      Exit 1 when a row's date is out of window or contradicts its page.

  research_checks.py sample <n-per-dir> <out.jsonl> <dir>... [--seed TEXT]
      Reproducible random sample of cited claims per directory, for an audit on another model family.

Workers invent URLs and statistics, and a page that loads is not proof of its date: these checks
exist because self-reports said "all sources tested" while citing pages that did not exist.
"""
import argparse
import json
import random
import re
import subprocess
import sys
import time
from collections import defaultdict
from concurrent.futures import ThreadPoolExecutor
from datetime import date, datetime, timezone
from email.utils import parsedate_to_datetime
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import urlparse

USER_AGENT = "research-checks/1.0 (citation verification)"
EVIDENCE_LABELS = ("TESTED", "DOCUMENTED", "REPORTED", "ASSUMED")
SKIPPED_FILES = {"VERIFY.md", "RUN_REPORT.md"}
SECONDS_BETWEEN_REQUESTS_PER_HOST = 1.0

URL_CANDIDATE = re.compile(r"https?://[^\s<>\"'`|\]]+")
TRAILING_PUNCTUATION = ".,;:!?*_\\"
LABEL = re.compile(r"\b(" + "|".join(EVIDENCE_LABELS) + r")\b")
NUMERIC_CLAIM = re.compile(
    r"\b\d[\d,.]*\s?%"
    r"|\b\d[\d,.]*\s?(x|×|times|million|billion|thousand|bn|k)\b"
    r"|\b(?!(?:19|20)\d\d\b)\d{2,}[\d,.]*\s+[A-Za-z]",
    re.I,
)
MONTH_DATE = re.compile(
    r"\b(Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|June?|July?|Aug(?:ust)?|Sept?(?:ember)?|"
    r"Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)\.? (\d{1,2}),? (20\d\d)\b")
UTC_OFFSET_WITHOUT_COLON = re.compile(r"([+-]\d\d)(\d\d)$")
FRACTIONAL_SECONDS = re.compile(r"\.(\d+)")
MONTHS = {m: i for i, m in enumerate(["jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"], 1)}
JSON_DATE_KEYS = re.compile(r'"(?:datePublished|published_at|publishedAt|dateCreated)"\s*:\s*"(\d{4}-\d{2}-\d{2}[^"]*)"')
META_DATE_NAMES = {
    "article:published_time", "og:published_time", "datepublished", "pubdate", "publish-date",
    "parsely-pub-date", "dc.date", "dc.date.issued", "citation_publication_date", "date",
}


# --- URLs -------------------------------------------------------------------------------------

def clean_url(raw):
    """Strip sentence punctuation and an unbalanced closing parenthesis (a Markdown link's own)."""
    url = raw.rstrip(TRAILING_PUNCTUATION)
    while url.endswith(")") and url.count(")") > url.count("("):
        url = url[:-1].rstrip(TRAILING_PUNCTUATION)
    return url


def is_http_url(text):
    """Only http(s) URLs with a host reach curl: anything else could be read as a curl option."""
    try:
        parsed = urlparse(text)
    except ValueError:
        return False
    return parsed.scheme in ("http", "https") and bool(parsed.netloc) and not any(c.isspace() for c in text)


def urls_in_text(text):
    found = []
    for raw in URL_CANDIDATE.findall(text):
        url = clean_url(raw)
        if "{" in url or not is_http_url(url) or "localhost" in urlparse(url).netloc:
            continue
        found.append(url)
    return found


def urls_in_json_string(text):
    """A JSON value that is exactly one URL is taken verbatim; prose punctuation rules don't apply."""
    stripped = text.strip()
    if is_http_url(stripped):
        return [stripped]
    return urls_in_text(text)


def strings_in_json(node):
    if isinstance(node, str):
        yield node
    elif isinstance(node, list):
        for item in node:
            yield from strings_in_json(item)
    elif isinstance(node, dict):
        for value in node.values():
            yield from strings_in_json(value)


def cited_urls(lane):
    urls = set()
    for path in sorted(lane.glob("*.md")):
        if path.name not in SKIPPED_FILES:
            urls.update(urls_in_text(path.read_text(errors="replace")))
    for path in sorted(lane.glob("*.jsonl")):
        for line in path.read_text(errors="replace").splitlines():
            try:
                row = json.loads(line)
            except json.JSONDecodeError:
                urls.update(urls_in_text(line))
                continue
            for text in strings_in_json(row):
                urls.update(urls_in_json_string(text))
    return urls


# --- Fetching ---------------------------------------------------------------------------------

def curl(url, *, keep_body):
    """Returns (curl exit code, HTTP status, body or '', curl error text)."""
    status_marker = "\n__HTTP_STATUS__"
    # -q (first) skips any .curlrc; --proto keeps redirects from reaching file:// or other schemes.
    command = ["curl", "-q", "-sS", "-L", "-m", "20", "--proto", "=http,https", "--proto-redir", "=http,https",
               "-A", USER_AGENT, "-w", status_marker + "%{http_code}"]
    if not keep_body:
        command += ["-o", "/dev/null"]
    completed = subprocess.run(command + [url], capture_output=True, text=True, errors="replace")
    body, _, status_text = completed.stdout.rpartition(status_marker)
    status = int(status_text) if status_text.isdigit() else 0
    return completed.returncode, status, body, completed.stderr.strip()[:120]


def fetch_all(urls, *, keep_body):
    """Fetch in parallel across hosts and sequentially within a host, to stay polite."""
    by_host = defaultdict(list)
    for url in sorted(u for u in urls if is_http_url(u)):
        by_host[urlparse(url).netloc].append(url)

    def fetch_host(host_urls):
        fetched = []
        for url in host_urls:
            fetched.append((url, curl(url, keep_body=keep_body)))
            time.sleep(SECONDS_BETWEEN_REQUESTS_PER_HOST)
        return fetched

    results = {}
    with ThreadPoolExecutor(max_workers=16) as pool:
        for fetched in pool.map(fetch_host, by_host.values()):
            results.update(fetched)
    return results


CURL_COULD_NOT_RESOLVE_HOST = 6


def link_bucket(curl_exit, status):
    if status in (404, 410) or curl_exit == CURL_COULD_NOT_RESOLVE_HOST:
        return "dead"
    if status in (401, 403, 429, 451, 503, 999):
        return "blocked"
    if curl_exit != 0 or status == 0:
        return "unreachable"
    if status >= 400:
        return "http_error"
    return "ok"


# --- Dates ------------------------------------------------------------------------------------

def to_utc_date(text):
    """The calendar date in UTC of an ISO date or timestamp, or None when it doesn't parse.
    Claimed and page dates both go through here, so one instant always yields one date."""
    text = str(text).strip()
    try:
        if len(text) == 10:
            return date.fromisoformat(text)
        # Python < 3.11 accepts only "+HH:MM" offsets and 3- or 6-digit fractions.
        normalised = UTC_OFFSET_WITHOUT_COLON.sub(r"\1:\2", text.replace("Z", "+00:00"))
        normalised = FRACTIONAL_SECONDS.sub(lambda match: "." + match.group(1)[:6].ljust(6, "0"), normalised)
        moment = datetime.fromisoformat(normalised)
        if moment.tzinfo is not None:
            moment = moment.astimezone(timezone.utc)
    except (ValueError, OverflowError):
        return None
    return moment.date()


class DateTags(HTMLParser):
    """Collects publication-date meta tags (either attribute order) and <time datetime> values."""

    def __init__(self):
        super().__init__()
        self.meta_dates = []
        self.published_time_tags = []
        self.other_time_tags = []

    def handle_starttag(self, tag, attrs):
        attributes = {key.lower(): (value or "") for key, value in attrs}
        if tag == "meta":
            name = (attributes.get("property") or attributes.get("name") or attributes.get("itemprop") or "").lower()
            if name in META_DATE_NAMES and attributes.get("content"):
                self.meta_dates.append(attributes["content"])
        elif tag == "time" and attributes.get("datetime"):
            if attributes.get("itemprop", "").lower() == "datepublished":
                self.published_time_tags.append(attributes["datetime"])
            else:
                self.other_time_tags.append(attributes["datetime"])


def page_date(body):
    """Returns (date, how). how is 'structured' (trustworthy) or 'hint' (needs a human look)."""
    tags = DateTags()
    try:
        tags.feed(body[:500_000])
    except Exception:  # malformed HTML still yields whatever was parsed before the error
        pass
    for candidate in tags.meta_dates + tags.published_time_tags:
        found = to_utc_date(candidate)
        if found:
            return found, "structured"
    match = JSON_DATE_KEYS.search(body)
    if match and to_utc_date(match.group(1)):
        return to_utc_date(match.group(1)), "structured"
    for candidate in tags.other_time_tags:
        found = to_utc_date(candidate)
        if found:
            return found, "hint"
    pub_date = re.search(r"<pubDate>([^<]+)</pubDate>", body)
    if pub_date:
        try:
            return parsedate_to_datetime(pub_date.group(1).strip()).date(), "hint"
        except (TypeError, ValueError):
            pass
    for month, day, year in MONTH_DATE.findall(body):
        try:
            return date(int(year), MONTHS[month.lower()[:3]], int(day)), "hint"
        except ValueError:
            continue
    return None, None


# --- Commands ---------------------------------------------------------------------------------

def check_candidate_rows(path, required_fields, window):
    malformed, out_of_window, count = [], [], 0
    for number, line in enumerate(path.read_text(errors="replace").splitlines(), 1):
        if not line.strip():
            continue
        count += 1
        try:
            row = json.loads(line)
        except json.JSONDecodeError:
            malformed.append((number, "not JSON"))
            continue
        if not isinstance(row, dict):
            malformed.append((number, "not a JSON object"))
            continue
        missing = [field for field in required_fields if not isinstance(row.get(field), str) or not row[field].strip()]
        if missing:
            malformed.append((number, "missing or not text: " + ", ".join(missing)))
        if isinstance(row.get("url"), str) and not is_http_url(row["url"].strip()):
            malformed.append((number, f"url is not an http(s) URL: {row['url'][:80]!r}"))
        if window and "published_at" not in row:
            malformed.append((number, "missing published_at, needed for the window check"))
        elif window:
            published = to_utc_date(row["published_at"])
            if published is None:
                malformed.append((number, f"bad published_at {row['published_at']!r}"))
            elif not window[0] <= published <= window[1]:
                out_of_window.append((number, published.isoformat(), str(row.get("title", ""))[:80]))
    return count, malformed, out_of_window


def unsupported_numeric_claims(lane):
    claims = []
    for path in sorted(lane.glob("*.md")):
        if path.name in SKIPPED_FILES:
            continue
        for number, line in enumerate(path.read_text(errors="replace").splitlines(), 1):
            stripped = line.strip()
            if stripped.startswith(("#", "|---", "```")) or not NUMERIC_CLAIM.search(stripped):
                continue
            if LABEL.search(stripped) and urls_in_text(stripped):
                continue
            claims.append((path.name, number, stripped))
    return claims


def command_links(args):
    lane = Path(args.lane_dir)
    if not lane.is_dir():
        sys.exit(f"not a directory: {lane}")
    fetched = fetch_all(cited_urls(lane), keep_body=False)
    buckets = defaultdict(list)
    for url, (curl_exit, status, _, error) in sorted(fetched.items()):
        buckets[link_bucket(curl_exit, status)].append(f"- {status or '---'} {url} {error}".rstrip())
    claims = unsupported_numeric_claims(lane)
    rows_path = lane / "candidates.jsonl"
    row_count, malformed, out_of_window = (0, [], [])
    if rows_path.exists():
        row_count, malformed, out_of_window = check_candidate_rows(rows_path, args.required.split(","), args.window)

    summary = (f"urls={len(fetched)} dead={len(buckets['dead'])} blocked={len(buckets['blocked'])} "
               f"unreachable={len(buckets['unreachable'])} http_error={len(buckets['http_error'])} "
               f"unsupported_claims={len(claims)} rows={row_count} malformed={len(malformed)} "
               f"out_of_window={len(out_of_window)}")
    sections = [
        ("Dead links (404/410/DNS): likely invented or wrong", buckets["dead"]),
        ("Unreachable (timeouts, TLS, redirect loops): check by hand", buckets["unreachable"]),
        ("Other HTTP errors: check by hand", buckets["http_error"]),
        ("Blocked (401/403/429/451/503): not necessarily wrong", buckets["blocked"]),
        (f"Numeric claims without both an evidence label ({', '.join(EVIDENCE_LABELS)}) and a URL",
         [f"- {name}:{number}: {text}" for name, number, text in claims]),
        ("Malformed candidate rows", [f"- row {number}: {problem}" for number, problem in malformed]),
        ("Candidate rows outside the window", [f"- row {number}: {day} {title}" for number, day, title in out_of_window]),
    ]
    report = [f"# VERIFY: {lane.name}", "", summary, ""]
    for heading, items in sections:
        report += [f"## {heading}", ""] + (items or ["- none"]) + [""]
    (lane / "VERIFY.md").write_text("\n".join(report))
    print(f"{lane.name}: {summary} -> {lane / 'VERIFY.md'}")
    needs_fixing = (buckets["dead"] or buckets["unreachable"] or buckets["http_error"]
                    or claims or malformed or out_of_window)
    return 1 if needs_fixing else 0


def command_dates(args):
    path = Path(args.rows)
    rows = []
    for line in path.read_text(errors="replace").splitlines():
        try:
            row = json.loads(line)
        except json.JSONDecodeError:
            continue
        if isinstance(row, dict):
            rows.append(row)
    fetched = fetch_all({row[args.url_field] for row in rows if isinstance(row.get(args.url_field), str)}, keep_body=True)
    page_dates = {}
    for url, (curl_exit, status, body, _) in fetched.items():
        page_dates[url] = page_date(body) if curl_exit == 0 and 200 <= status < 300 else ("fetch_failed", status)

    report = defaultdict(list)
    for row in rows:
        url = row.get(args.url_field)
        if not isinstance(url, str) or url not in page_dates:
            report["invalid_url"].append({"url": url})
            continue
        raw_claim = row.get(args.date_field)
        claimed = to_utc_date(raw_claim) if isinstance(raw_claim, str) else None
        if args.date_field in row and claimed is None:
            report["bad_claimed_date"].append({"url": url, "claimed": raw_claim})
            continue
        found, how = page_dates[url]
        entry = {"url": url, "claimed": claimed.isoformat() if claimed else None}
        if found == "fetch_failed":
            report["fetch_failed"].append(dict(entry, http_status=how))
            continue
        if found is None:
            report["no_date"].append(entry)
            continue
        entry.update(page_date=found.isoformat(), how=how)
        inside = args.window is None or args.window[0] <= found <= args.window[1]
        if how == "hint":
            report["hint_only" if inside else "hint_outside_window"].append(entry)
        elif not inside:
            report["outside_window"].append(entry)
        elif claimed and claimed != found:
            report["claimed_mismatch"].append(entry)
        else:
            report["ok"].append(entry)
    out = path.with_suffix(".dates.json")
    out.write_text(json.dumps(report, indent=1))
    counts = " ".join(f"{key}={len(report[key])}" for key in
                      ("ok", "outside_window", "claimed_mismatch", "hint_outside_window", "hint_only", "no_date", "fetch_failed",
                       "bad_claimed_date", "invalid_url"))
    print(f"{path}: rows={len(rows)} {counts} -> {out}")
    problems = ("outside_window", "claimed_mismatch", "bad_claimed_date", "invalid_url")
    return 1 if any(report[key] for key in problems) else 0


def command_sample(args):
    sampled = []
    for directory in map(Path, args.dirs):
        labelled, unlabelled = [], []
        for path in sorted(directory.glob("*.md")):
            if path.name in SKIPPED_FILES:
                continue
            for number, line in enumerate(path.read_text(errors="replace").splitlines(), 1):
                urls = urls_in_text(line)
                if not urls:
                    continue
                claim = {"dir": directory.name, "file": path.name, "line": number, "claim": line.strip(), "urls": urls}
                (labelled if LABEL.search(line) else unlabelled).append(claim)
        pool = labelled or unlabelled
        random.Random(f"{args.seed}-{directory.name}").shuffle(pool)
        sampled += pool[:args.n_per_dir]
    Path(args.out).write_text("".join(json.dumps(claim) + "\n" for claim in sampled))
    print(f"{len(sampled)} claims sampled -> {args.out}")
    return 0


def iso_date(text):
    try:
        return date.fromisoformat(text)
    except ValueError:
        raise argparse.ArgumentTypeError(f"not a YYYY-MM-DD date: {text}")


def window_argument(parser):
    parser.add_argument("--window", nargs=2, type=iso_date, metavar=("START", "END"),
                        help="inclusive YYYY-MM-DD dates a source must be published within")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)

    links = commands.add_parser("links", help="fetch cited URLs, flag dead links and unsupported claims")
    links.add_argument("lane_dir")
    links.add_argument("--required", default="url", help="comma-separated fields every candidates.jsonl row needs")
    window_argument(links)

    dates = commands.add_parser("dates", help="check each row's page date against the window and its claim")
    dates.add_argument("rows")
    dates.add_argument("--url-field", default="url")
    dates.add_argument("--date-field", default="published_at")
    window_argument(dates)

    sample = commands.add_parser("sample", help="sample cited claims for an independent audit")
    sample.add_argument("n_per_dir", type=int)
    sample.add_argument("out")
    sample.add_argument("dirs", nargs="+")
    sample.add_argument("--seed", default="claims-audit")

    args = parser.parse_args()
    handler = {"links": command_links, "dates": command_dates, "sample": command_sample}[args.command]
    sys.exit(handler(args))


if __name__ == "__main__":
    main()
