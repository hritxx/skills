"""Pure-function tests for research_checks.py. Run: python3 -m unittest discover -s tests"""
import importlib.util
import tempfile
import unittest
from datetime import date
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent.parent / "skills/agent-orchestration/scripts/research_checks.py"
spec = importlib.util.spec_from_file_location("research_checks", SCRIPT)
checks = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checks)


class UrlExtraction(unittest.TestCase):
    def test_keeps_balanced_parentheses_inside_a_url(self):
        text = "See [Python](https://en.wikipedia.org/wiki/Python_(programming_language)) for details."
        self.assertEqual(checks.urls_in_text(text), ["https://en.wikipedia.org/wiki/Python_(programming_language)"])

    def test_keeps_commas_inside_a_url(self):
        text = "Source: https://example.com/a,b,c/page, retrieved today"
        self.assertEqual(checks.urls_in_text(text), ["https://example.com/a,b,c/page"])

    def test_strips_markdown_link_parenthesis_and_sentence_punctuation(self):
        self.assertEqual(checks.urls_in_text("[docs](https://example.com/docs)."), ["https://example.com/docs"])

    def test_skips_localhost_and_templates(self):
        self.assertEqual(checks.urls_in_text("http://localhost:3000/x and https://api.example.com/{id}"), [])

    def test_finds_urls_nested_in_jsonl_rows(self):
        with tempfile.TemporaryDirectory() as directory:
            lane = Path(directory)
            (lane / "candidates.jsonl").write_text('{"url": "https://example.com/a", "refs": ["https://example.org/b"]}\n')
            self.assertEqual(checks.cited_urls(lane), {"https://example.com/a", "https://example.org/b"})


class UrlSafety(unittest.TestCase):
    def test_a_curl_option_is_never_treated_as_a_url(self):
        self.assertFalse(checks.is_http_url("--config=/tmp/evil.curlrc"))
        self.assertEqual(checks.urls_in_json_string("--config=/tmp/evil.curlrc"), [])

    def test_ipv6_citation_does_not_crash(self):
        self.assertEqual(checks.urls_in_text("see http://[::1]/x"), [])

    def test_json_value_that_is_a_url_is_kept_verbatim(self):
        self.assertEqual(checks.urls_in_json_string("https://example.com/search?q=hello!"), ["https://example.com/search?q=hello!"])
        self.assertEqual(checks.urls_in_json_string("https://example.com/a'b"), ["https://example.com/a'b"])


class LinkBuckets(unittest.TestCase):
    def test_dns_failure_is_dead(self):
        self.assertEqual(checks.link_bucket(6, 0), "dead")

    def test_timeout_with_redirect_status_is_not_silently_ok(self):
        self.assertEqual(checks.link_bucket(28, 301), "unreachable")

    def test_every_status_lands_in_exactly_one_bucket(self):
        for status in (200, 301, 400, 404, 405, 410, 429, 500, 502, 999):
            self.assertIn(checks.link_bucket(0, status), {"ok", "dead", "blocked", "http_error", "unreachable"})


class NumericClaims(unittest.TestCase):
    def flagged(self, line):
        with tempfile.TemporaryDirectory() as directory:
            Path(directory, "REPORT.md").write_text(line + "\n")
            return bool(checks.unsupported_numeric_claims(Path(directory)))

    def test_label_without_url_is_still_flagged(self):
        self.assertTrue(self.flagged("Adoption rose 60% last quarter (REPORTED)."))

    def test_url_without_label_is_still_flagged(self):
        self.assertTrue(self.flagged("Adoption rose 60% last quarter https://example.com/report"))

    def test_bare_count_is_flagged(self):
        self.assertTrue(self.flagged("The report linked 280 articles this week."))

    def test_label_and_url_pass(self):
        self.assertFalse(self.flagged("Adoption rose 60% (REPORTED, https://example.com/report)."))

    def test_year_alone_is_not_a_claim(self):
        self.assertFalse(self.flagged("The project started in 2024 with a small team."))


class CandidateRows(unittest.TestCase):
    def rows(self, text, window=None):
        with tempfile.NamedTemporaryFile("w", suffix=".jsonl", delete=False) as handle:
            handle.write(text)
        return checks.check_candidate_rows(Path(handle.name), ["url"], window)

    def test_non_object_json_rows_are_reported_not_crashed_on(self):
        _, malformed, _ = self.rows("[]\nnull\n")
        self.assertEqual([problem for _, problem in malformed], ["not a JSON object", "not a JSON object"])

    def test_last_fractional_second_of_window_is_inside(self):
        window = (date(2027, 3, 1), date(2027, 3, 7))
        _, _, outside = self.rows('{"url": "https://e.com", "published_at": "2027-03-07T23:59:59.500Z"}\n', window)
        self.assertEqual(outside, [])

    def test_non_text_url_is_malformed(self):
        _, malformed, _ = self.rows('{"url": 42}\n{"url": ["https://example.com"]}\n')
        self.assertEqual(len(malformed), 2)

    def test_non_http_url_is_malformed(self):
        _, malformed, _ = self.rows('{"url": "--config=/tmp/x"}\n')
        self.assertTrue(any("not an http(s) URL" in problem for _, problem in malformed))

    def test_missing_date_is_malformed_when_a_window_applies(self):
        _, malformed, _ = self.rows('{"url": "https://e.com"}\n', (date(2027, 3, 1), date(2027, 3, 7)))
        self.assertTrue(any("missing published_at" in problem for _, problem in malformed))

    def test_impossible_time_is_malformed_not_truncated_to_its_date(self):
        _, malformed, _ = self.rows('{"url": "https://e.com", "published_at": "2027-03-03T99:99:99Z"}\n',
                                    (date(2027, 3, 1), date(2027, 3, 7)))
        self.assertTrue(any("bad published_at" in problem for _, problem in malformed))

    def test_row_before_window_is_outside(self):
        window = (date(2027, 3, 1), date(2027, 3, 7))
        _, _, outside = self.rows('{"url": "https://e.com", "published_at": "2025-01-01"}\n', window)
        self.assertEqual(len(outside), 1)


class PageDates(unittest.TestCase):
    def test_meta_with_content_before_property_is_structured(self):
        html = '<meta content="2027-03-02T10:00:00Z" property="article:published_time">'
        self.assertEqual(checks.page_date(html), (date(2027, 3, 2), "structured"))

    def test_json_ld_date_published_is_structured(self):
        html = '<script type="application/ld+json">{"datePublished": "2027-03-03"}</script>'
        self.assertEqual(checks.page_date(html), (date(2027, 3, 3), "structured"))

    def test_api_published_at_is_structured(self):
        self.assertEqual(checks.page_date('{"published_at": "2027-03-04T00:00:00Z"}'), (date(2027, 3, 4), "structured"))

    def test_unrelated_time_element_is_only_a_hint(self):
        html = '<p>Embedded tweet <time datetime="2024-05-01">May 1</time></p>'
        self.assertEqual(checks.page_date(html), (date(2024, 5, 1), "hint"))

    def test_rss_pub_date_is_read_as_a_hint(self):
        self.assertEqual(checks.page_date("<item><pubDate>Tue, 02 Mar 2027 08:00:00 GMT</pubDate></item>"),
                         (date(2027, 3, 2), "hint"))

    def test_impossible_text_date_does_not_crash(self):
        self.assertEqual(checks.page_date("Posted Feb 30, 2026, then Mar 3, 2026"), (date(2026, 3, 3), "hint"))

    def test_same_instant_yields_same_date_for_claim_and_page(self):
        stamp = "2027-03-07T23:30:00-05:00"
        page, _ = checks.page_date(f'<meta property="article:published_time" content="{stamp}">')
        self.assertEqual(page, checks.to_utc_date(stamp))

    def test_out_of_range_timestamp_is_no_date_not_a_crash(self):
        self.assertEqual(checks.to_utc_date("0001-01-01T00:00:00+01:00"), None)

    def test_offset_without_colon_and_odd_fraction_parse_on_old_pythons(self):
        self.assertEqual(checks.to_utc_date("2024-05-01T10:00:00+0000"), date(2024, 5, 1))
        self.assertEqual(checks.to_utc_date("2024-05-01T10:00:00.12+00:00"), date(2024, 5, 1))

    def test_ordinary_words_are_not_read_as_months(self):
        self.assertEqual(checks.page_date("<p>Marketing 12, 2025 recap. Published Mar 3, 2027</p>"), (date(2027, 3, 3), "hint"))

    def test_page_with_no_date(self):
        self.assertEqual(checks.page_date("<html><body>hello</body></html>"), (None, None))


if __name__ == "__main__":
    unittest.main()
