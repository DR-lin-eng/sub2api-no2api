import { GENERAL_AND_PRODUCT_NAV_GROUPS } from "./generalAndProductNav";
import { OPERATIONS_NAV_GROUPS } from "./operationsNav";
import { SECURITY_AND_GATEWAY_NAV_GROUPS } from "./securityAndGatewayNav";
import type {
  SettingsNavGroup,
  SettingsNavItem,
  SettingsNavVisibilityContext,
  SettingsTabKey,
} from "./types";

export {
  SETTINGS_TAB_LABEL_KEYS,
  type SettingsNavGroup,
  type SettingsNavItem,
  type SettingsNavVisibilityContext,
  type SettingsTabKey,
} from "./types";

export const SETTINGS_NAV_GROUPS: readonly SettingsNavGroup[] = [
  ...GENERAL_AND_PRODUCT_NAV_GROUPS,
  ...SECURITY_AND_GATEWAY_NAV_GROUPS,
  ...OPERATIONS_NAV_GROUPS,
];

export interface ResolvedSettingsNavGroup {
  id: string;
  tab: SettingsTabKey;
  labelKey: string;
  items: SettingsNavItem[];
}

export function resolveVisibleGroupsForTab(
  tab: SettingsTabKey,
  ctx: SettingsNavVisibilityContext,
): ResolvedSettingsNavGroup[] {
  const result: ResolvedSettingsNavGroup[] = [];
  for (const group of SETTINGS_NAV_GROUPS) {
    if (group.tab !== tab) continue;
    const items = group.items.filter((item) => !item.visible || item.visible(ctx));
    if (items.length > 0) {
      result.push({
        id: group.id,
        tab: group.tab,
        labelKey: group.labelKey,
        items,
      });
    }
  }
  return result;
}

export function resolveAllVisibleItems(
  ctx: SettingsNavVisibilityContext,
): SettingsNavItem[] {
  const items: SettingsNavItem[] = [];
  for (const group of SETTINGS_NAV_GROUPS) {
    for (const item of group.items) {
      if (!item.visible || item.visible(ctx)) {
        items.push(item);
      }
    }
  }
  return items;
}
