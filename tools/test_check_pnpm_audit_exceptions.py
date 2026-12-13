import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


CHECKER = Path(__file__).with_name("check_pnpm_audit_exceptions.py")
EXCEPTION = """version: 1
exceptions:
  - package: example
    advisory: TEST-1
    severity: high
    mitigation: synthetic fixture
    expires_on: 2099-12-31
"""
ADVISORY = {"module_name": "example", "severity": "high", "id": "TEST-1"}


class AuditReportTest(unittest.TestCase):
    def check_report(self, report, status=0, exceptions="exceptions: []", ok=False):
        with tempfile.TemporaryDirectory() as tmp:
            audit = Path(tmp) / "audit.json"
            allowlist = Path(tmp) / "exceptions.yml"
            audit.write_text(report if isinstance(report, str) else json.dumps(report))
            allowlist.write_text(exceptions)
            proc = subprocess.run(
                [sys.executable, str(CHECKER), "--audit", str(audit),
                 "--audit-status", str(status), "--exceptions", str(allowlist)],
                text=True, capture_output=True, check=False,
            )
        self.assertEqual(proc.returncode, 0 if ok else 1, proc.stderr)
        self.assertNotIn("Traceback", proc.stderr)
        self.assertNotIn("private-registry-response", proc.stderr)

    def test_clean_reports(self):
        for field in ("advisories", "vulnerabilities"):
            self.check_report({field: {}}, ok=True)
            self.check_report({field: {}}, status=1)

    def test_failed_or_incomplete_reports(self):
        for report in (
            "", "{", [], None, {}, {"metadata": {}},
            {"error": {"message": "private-registry-response"}, "advisories": {}},
            {"advisories": None}, {"advisories": [], "vulnerabilities": {}},
            {"advisories": {}, "metadata": {"vulnerabilities": {"high": 1}}},
            {"advisories": {}, "metadata": {"vulnerabilities": {"critical": -1}}},
            {"advisories": {"1": {"module_name": "example", "severity": "high", "cves": {"a": 1}}}},
            {"advisories": {"1": None}}, {"advisories": {"1": {"severity": "high"}}},
            {"vulnerabilities": {"example": {"severity": "critical", "via": []}}},
            {"vulnerabilities": {"example": {"via": ["other"]}}},
        ):
            with self.subTest(report=report):
                self.check_report(report)

    def test_only_explicit_current_exceptions_match(self):
        report = {"advisories": {"1": ADVISORY}}
        self.check_report(report)
        self.check_report(report, 1, EXCEPTION, ok=True)
        self.check_report(report, 2, EXCEPTION)
        self.check_report(report, 1, EXCEPTION.replace("2099", "2000"))
        self.check_report({"advisories": {}}, 0, EXCEPTION.replace("2099", "2000"))
        self.check_report(report, 1, EXCEPTION.replace("high", "critical"))
        self.check_report(report, 1, EXCEPTION.replace("TEST-1", "TEST-2"))

    def test_via_identity_and_severity(self):
        report = {"vulnerabilities": {"example": {"severity": "high", "via": [
            {"source": 123}, {"github_advisory_id": "TEST-1"},
        ]}}}
        self.check_report(report, 1, EXCEPTION)
        report["vulnerabilities"]["example"]["via"] = ["TEST-1"]
        self.check_report(report, 1, EXCEPTION, ok=True)
        report["advisories"] = {"1": dict(ADVISORY, severity="critical")}
        self.check_report(report, 1, EXCEPTION)
