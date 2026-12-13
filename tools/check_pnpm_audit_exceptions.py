#!/usr/bin/env python3
import argparse
import json
import sys
from datetime import date


HIGH_SEVERITIES = {"high", "critical"}
REQUIRED_FIELDS = {"package", "advisory", "severity", "mitigation", "expires_on"}


def split_kv(line: str) -> tuple[str, str]:
    # 解析 "key: value" 形式的简单 YAML 行，并去除引号。
    key, value = line.split(":", 1)
    value = value.strip()
    if (value.startswith('"') and value.endswith('"')) or (
        value.startswith("'") and value.endswith("'")
    ):
        value = value[1:-1]
    return key.strip(), value


def parse_exceptions(path: str) -> list[dict]:
    # 轻量解析异常清单，避免引入额外依赖。
    exceptions = []
    current = None
    with open(path, "r", encoding="utf-8") as handle:
        for raw in handle:
            line = raw.strip()
            if not line or line.startswith("#"):
                continue
            if line.startswith("version:") or line.startswith("exceptions:"):
                continue
            if line.startswith("- "):
                if current:
                    exceptions.append(current)
                current = {}
                line = line[2:].strip()
                if line:
                    key, value = split_kv(line)
                    current[key] = value
                continue
            if current is not None and ":" in line:
                key, value = split_kv(line)
                current[key] = value
    if current:
        exceptions.append(current)
    return exceptions


def pick_advisory_id(advisory: dict) -> str | None:
    # 优先使用可稳定匹配的标识（GHSA/URL/CVE），避免误匹配到其他同名漏洞。
    cves = advisory.get("cves") or []
    if not isinstance(cves, list):
        raise ValueError("invalid advisory CVEs")
    return (
        advisory.get("github_advisory_id")
        or advisory.get("url")
        or (cves[0] if cves else None)
        or (str(advisory.get("id")) if advisory.get("id") is not None else None)
        or advisory.get("title")
        or advisory.get("advisory")
        or advisory.get("overview")
    )


def iter_vulns(data: dict):
    # Registry errors can also be JSON. Do not print the raw response.
    if not isinstance(data, dict) or "error" in data or data.get("errors"):
        raise ValueError("audit did not return a successful report")
    if not ({"advisories", "vulnerabilities"} & data.keys()):
        raise ValueError("missing advisories or vulnerabilities")
    for field in ("advisories", "vulnerabilities"):
        entries = data.get(field, {})
        if not isinstance(entries, dict):
            raise ValueError(f"invalid {field} collection")
        for key, item in entries.items():
            if not isinstance(item, dict):
                raise ValueError(f"invalid entry in {field}")
            name = key if field == "vulnerabilities" else item.get("module_name") or item.get("name")
            severity = item.get("severity")
            if not isinstance(name, str) or not name.strip():
                raise ValueError("missing package name")
            if not isinstance(severity, str) or normalize_severity(severity) not in {
                "info", "low", "moderate", "high", "critical"
            }:
                raise ValueError(f"invalid severity for {name}")
            if field == "advisories":
                yield name, severity, pick_advisory_id(item), item.get("title")
                continue

            via = item.get("via")
            if isinstance(via, str):
                via = [via]
            if not isinstance(via, list) or not via:
                raise ValueError(f"missing advisory references for {name}")
            for ref in via:
                if isinstance(ref, str) and ref.strip():
                    yield name, severity, ref, ref
                elif isinstance(ref, dict):
                    advisory_id = (
                        ref.get("github_advisory_id") or ref.get("url")
                        or ref.get("source") or ref.get("title") or ref.get("name")
                    )
                    yield name, severity, advisory_id, ref.get("title")
                else:
                    raise ValueError(f"invalid advisory reference for {name}")


def normalize_severity(severity: str) -> str:
    # 统一大小写，避免比较失败。
    return (severity or "").strip().lower()


def normalize_package(name: str) -> str:
    # 包名只去掉首尾空白，保留原始大小写，同时兼容非字符串输入。
    if name is None:
        return ""
    return str(name).strip()


def normalize_advisory(advisory: str) -> str:
    # advisory 统一为小写匹配，避免 GHSA/URL 因大小写差异导致漏匹配。
    # pnpm 的 source 字段可能是数字，这里统一转为字符串以保证可比较。
    if advisory is None:
        return ""
    return str(advisory).strip().lower()


def parse_date(value: str) -> date | None:
    # 仅接受 ISO8601 日期格式，非法值视为无效。
    try:
        return date.fromisoformat(value)
    except ValueError:
        return None


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--audit", required=True)
    parser.add_argument("--exceptions", required=True)
    parser.add_argument("--audit-status", type=int, default=0)
    args = parser.parse_args()

    try:
        with open(args.audit, "r", encoding="utf-8") as handle:
            report = json.load(handle)
        findings = list(iter_vulns(report))
        severities = {normalize_severity(finding[1]) for finding in findings}
        metadata = report.get("metadata", {})
        counts = metadata.get("vulnerabilities", {}) if isinstance(metadata, dict) else None
        if not isinstance(counts, dict):
            raise ValueError("invalid audit metadata")
        for severity in HIGH_SEVERITIES:
            count = counts.get(severity, 0)
            if type(count) is not int or count < 0:
                raise ValueError(f"invalid {severity} count")
            if count and severity not in severities:
                raise ValueError(f"missing {severity} findings listed in metadata")
        # pnpm exits 1 for findings at --audit-level=high as well as for
        # operational failures. Only the former can be covered by exceptions.
        if args.audit_status not in (0, 1) or (
            args.audit_status == 1
            and not severities.intersection(HIGH_SEVERITIES)
        ):
            raise ValueError(f"unexpected pnpm exit status {args.audit_status}")
        exceptions = parse_exceptions(args.exceptions)
    except (OSError, ValueError) as err:
        sys.stderr.write(f"Invalid or failed pnpm audit report: {err}\n")
        return 1

    # 读取异常清单并建立索引，便于快速匹配包名 + advisory。
    exception_index = {}
    errors = []
    today = date.today()

    for exc in exceptions:
        missing = [field for field in REQUIRED_FIELDS if not exc.get(field)]
        if missing:
            errors.append(
                f"Exception missing required fields {missing}: {exc.get('package', '<unknown>')}"
            )
            continue
        exc_severity = normalize_severity(exc.get("severity"))
        exc_package = normalize_package(exc.get("package"))
        exc_advisory = normalize_advisory(exc.get("advisory"))
        exc_date = parse_date(exc.get("expires_on"))
        if exc_date is None:
            errors.append(
                f"Exception has invalid expires_on date: {exc.get('package', '<unknown>')}"
            )
            continue
        if not exc_package or not exc_advisory:
            errors.append("Exception missing package or advisory value")
            continue
        key = (exc_package, exc_advisory)
        if key in exception_index:
            errors.append(
                f"Duplicate exception for {exc_package} advisory {exc.get('advisory')}"
            )
            continue
        if exc_date < today:
            errors.append(f"Exception expired: {exc_package} [{exc_advisory}] on {exc_date}")
        exception_index[key] = exc_severity

    missing_exceptions = []

    # 去重处理：同一包名 + advisory 可能在不同字段重复出现。
    seen = set()
    for name, severity, advisory_id, title in findings:
        sev = normalize_severity(severity)
        if sev not in HIGH_SEVERITIES:
            continue
        advisory_key = normalize_advisory(advisory_id)
        if not advisory_key:
            errors.append(
                f"High/Critical vulnerability missing advisory id: {name} ({sev})"
            )
            continue
        key = (normalize_package(name), advisory_key)
        if (key, sev) in seen:
            continue
        seen.add((key, sev))
        exc = exception_index.get(key)
        if exc is None:
            missing_exceptions.append((name, sev, advisory_id, title))
            continue
        if exc != sev:
            errors.append(
                "Exception severity mismatch: "
                f"{name} ({advisory_id}) expected {sev}, got {exc}"
            )

    if missing_exceptions:
        errors.append("High/Critical vulnerabilities missing exceptions:")
        for name, sev, advisory_id, title in missing_exceptions:
            label = f"{name} ({sev})"
            if advisory_id:
                label = f"{label} [{advisory_id}]"
            if title:
                label = f"{label}: {title}"
            errors.append(f"- {label}")

    if errors:
        sys.stderr.write("\n".join(errors) + "\n")
        return 1

    print("Audit exceptions validated.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
