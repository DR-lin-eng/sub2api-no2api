#!/usr/bin/env python3
"""Check Vite's emitted dependency graph, without relying on hashed filenames."""

import json
import sys
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
ACCOUNT_WIDGETS = (
    "AccountInspectorDrawer", "CreateAccountWizard", "EditAccountDialog",
    "AdminAccountStatsDialog", "AdminAccountTestDialog", "AdminReAuthAccountDialog",
    "BulkEditAccountDialog", "TempUnschedStatusDialog", "ScheduledTestsPanel",
    "ImportDataDialog", "SyncFromCrsDialog", "UpstreamModelSyncResultsDialog",
)


def check(manifest: dict) -> None:
    def named(name):
        matches = [key for key, entry in manifest.items() if entry.get("name") == name]
        if len(matches) != 1:
            raise ValueError(f"expected one {name} chunk, got {matches}")
        return matches[0]

    def static_dependencies(key):
        pending = [key]
        seen = set()
        while pending:
            current = pending.pop()
            if current not in seen:
                seen.add(current)
                pending.extend(manifest[current].get("imports", []))
        return seen

    accounts, settings = named("AccountsPage"), named("SettingsPage")
    initial = set().union(*(static_dependencies(key) for key in ("index.html", accounts, settings)))

    def require_lazy(key):
        if not manifest.get(key, {}).get("isDynamicEntry") or key in initial:
            raise ValueError(f"expected a separate, lazy-loaded chunk for {key}")

    for name in ACCOUNT_WIDGETS:
        require_lazy(f"src/features/admin-accounts/presentation/widgets/{name}.vue")
    tabs = ROOT / "frontend/src/features/admin-settings/presentation/widgets/settings-tabs"
    if not (tabs / "SettingsGeneralTab.vue").is_file():
        raise ValueError("could not locate the settings tabs")
    for tab in tabs.glob("Settings*Tab.vue"):
        if tab.name != "SettingsGeneralTab.vue":
            require_lazy(tab.relative_to(ROOT / "frontend").as_posix())
    require_lazy("src/features/billing/paymentProviderDialog.ts")
    require_lazy("src/common/pages/CustomHomeContent.vue")
    home = static_dependencies("src/common/pages/HomePage.vue")
    for dependency in ("vendor-markdown", "vendor-misc"):
        if named(dependency) in home:
            raise ValueError(f"default home eagerly loads {dependency}")
    if not manifest["index.html"]["file"].startswith("assets/s2a-app-"):
        raise ValueError("the application entry needs an unambiguous filename for module preloads")
    for name in ("vendor-cap-widget", "vendor-xlsx"):
        require_lazy(named(name))

    for language in ("zh", "en"):
        prefix = f"src/core/i18n/locales/{language}/admin/"
        shared = prefix + "shared.ts"
        require_lazy(shared)
        shared_dependencies = static_dependencies(shared)
        for scope in ("accounts", "settings", "ops"):
            key = prefix + scope + ".ts"
            require_lazy(key)
            if key in shared_dependencies:
                raise ValueError(f"{shared} eagerly imports {key}")


if __name__ == "__main__":
    path = Path(sys.argv[1]) if len(sys.argv) > 1 else ROOT / "backend/internal/transport/webassets/dist/.vite/manifest.json"
    try:
        check(json.loads(path.read_text(encoding="utf-8")))
    except (KeyError, OSError, ValueError) as error:
        sys.exit(f"Frontend chunk check failed: {error}")
    print("Frontend lazy chunks verified.")
