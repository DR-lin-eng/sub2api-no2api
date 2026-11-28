# Layout Components

Vue 3 layout components for the Sub2API frontend, built with Composition API, TypeScript, and TailwindCSS.

## Files

| File | Responsibility |
| --- | --- |
| `AppLayout.vue` | Main authenticated shell pairing `AppSidebar`, `AppHeader`, and the `<main>` content slot |
| `AppSidebar.vue` | Responsive sidebar with semantic sections, collapsible 2-level groups, inline menu filter, persisted collapse/expand state, mobile drawer, and onboarding anchors |
| `sidebarNavigation.ts` | Declarative navigation configuration, feature-flag/permission/simple-mode filtering, single-child smart flattening, active matching, and search helpers |
| `SidebarFlyoutMenu.vue` | Collapsed-mode (72px) floating submenu popover positioned relative to the hovered/clicked group trigger |
| `SidebarCommandPalette.vue` | Global `Cmd+K` / `Ctrl+K` quick-jump palette with keyboard navigation |
| `AppHeader.vue` | Sticky glass header with mobile menu button, route title/description, announcements, docs/plaza links, locale switcher, balance/subscription pills, and user menu |
| `AuthLayout.vue` | Centered card layout for login, registration, and OAuth completion pages |
| `TablePageLayout.vue` | Shared filter + table + pagination viewport layout |

## Navigation Conventions

- **Admin sidebar** groups entries into 5 semantic sections (`Overview`, `Supply & Routing`, `Users & Commerce`, `Operations`, `Security & System`) and keeps the admin's `My Account` area at the bottom as a default-collapsed collapsible section (auto-expanded on personal routes or during the onboarding tour).
- **User sidebar** groups entries into 4 semantic sections (`Workspace`, `AI Tools & MCP`, `Billing & Rewards`, `Account & Support`).
- **Smart flattening**: Any `expandOnly` group reduced to 1 visible child by feature flags, permissions, or simple mode is promoted to a direct link; groups with 0 visible children are removed.
- **Icons**: Sidebar icons reuse `Icon.vue` / `iconPaths.ts` instead of inline SVG render functions. Custom menu SVGs pass through `sanitizeSvg`.
- **Persistence**: Sidebar collapse state and per-group expand overrides live in `useAppStore` and persist via `safeLocalStorage`.
