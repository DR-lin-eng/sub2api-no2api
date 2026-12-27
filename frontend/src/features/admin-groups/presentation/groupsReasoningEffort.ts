import type { GroupPlatform, ReasoningEffortMapping } from "@/types/group";

const openAIReasoningEffortValues = [
  "minimal",
  "low",
  "medium",
  "high",
  "xhigh",
  "max",
] as const;

const anthropicReasoningEffortValues = [
  "low",
  "medium",
  "high",
  "xhigh",
  "max",
] as const;

const reasoningEffortValuesForPlatform = (
  platform: GroupPlatform,
): readonly string[] => {
  if (platform === "anthropic") return anthropicReasoningEffortValues;
  return platform === "openai" || platform === "composite"
    ? openAIReasoningEffortValues
    : [];
};

export function supportsReasoningEffortPolicyPlatform(
  platform: GroupPlatform,
): boolean {
  return (
    platform === "anthropic" || platform === "openai" || platform === "composite"
  );
}

export function reasoningEffortOptionsForPlatform(platform: GroupPlatform) {
  return reasoningEffortValuesForPlatform(platform).map((value) => ({
    value,
    label: value,
  }));
}

export function normalizeReasoningEffortForPlatform(
  platform: GroupPlatform,
  value: string | null | undefined,
): string {
  const normalized = value?.trim().toLowerCase() ?? "";
  return reasoningEffortValuesForPlatform(platform).some(
    (allowed) => allowed === normalized,
  )
    ? normalized
    : "";
}

export interface ReasoningEffortMappingRow extends ReasoningEffortMapping {
  id: string;
}

export type ReasoningEffortMappingErrorCode =
  | "fromRequired"
  | "toRequired"
  | "duplicateFrom"
  | "unsupportedFrom"
  | "unsupportedTo";

export type ReasoningEffortMappingErrors = Record<
  string,
  Partial<Record<"from" | "to", ReasoningEffortMappingErrorCode>>
>;

let nextMappingRowID = 0;

export function createReasoningEffortMappingRow(
  mapping: Partial<ReasoningEffortMapping> = {},
): ReasoningEffortMappingRow {
  nextMappingRowID += 1;
  return {
    id: `reasoning-effort-mapping-${nextMappingRowID}`,
    from: mapping.from ?? "",
    to: mapping.to ?? "",
    match_type: mapping.match_type ?? "exact",
    model: mapping.model ?? "",
  };
}

function normalizeMappingField(platform: GroupPlatform, raw: string, special: "none" | "deny") {
  if (supportsReasoningEffortPolicyPlatform(platform) && raw?.trim().toLowerCase() === special) return special;
  return normalizeReasoningEffortForPlatform(platform, raw);
}

export function reasoningEffortMappingsToRows(
  mappings?: ReasoningEffortMapping[] | null,
  platform: GroupPlatform = "openai",
): ReasoningEffortMappingRow[] {
  return (mappings ?? []).flatMap((mapping) => {
    const from = normalizeMappingField(platform, mapping.from, "none");
    const to = normalizeMappingField(platform, mapping.to, "deny");
    return from && to
      ? [
          createReasoningEffortMappingRow({
            from,
            to,
            match_type: mapping.match_type || "exact",
            model: mapping.model?.trim() ?? "",
          }),
        ]
      : [];
  });
}

export function reasoningEffortMappingsToAPI(
  rows: ReasoningEffortMappingRow[],
): ReasoningEffortMapping[] {
  return rows.map((row) => {
    const model = row.model?.trim() ?? "";
    return model
      ? {
          from: row.from.trim(),
          to: row.to.trim(),
          match_type: row.match_type || "exact",
          model,
        }
      : { from: row.from.trim(), to: row.to.trim() };
  });
}

export function validateReasoningEffortMappings(
  rows: ReasoningEffortMappingRow[],
  platform: GroupPlatform = "openai",
): ReasoningEffortMappingErrors {
  const errors: ReasoningEffortMappingErrors = {};
  const sourceRows = new Map<string, ReasoningEffortMappingRow[]>();

  rows.forEach((row) => {
    const from = row.from.trim();
    const to = row.to.trim();
    if (!from) {
      errors[row.id] = { ...errors[row.id], from: "fromRequired" };
    } else if (!normalizeMappingField(platform, from, "none")) {
      errors[row.id] = { ...errors[row.id], from: "unsupportedFrom" };
    } else {
      const model = row.model?.trim().toLowerCase() ?? "";
      const key = model
        ? `${row.match_type || "exact"}:${model}:${from.toLowerCase()}`
        : from.toLowerCase();
      sourceRows.set(key, [...(sourceRows.get(key) ?? []), row]);
    }
    if (!to) {
      errors[row.id] = { ...errors[row.id], to: "toRequired" };
    } else if (!normalizeMappingField(platform, to, "deny")) {
      errors[row.id] = { ...errors[row.id], to: "unsupportedTo" };
    }
  });

  sourceRows.forEach((duplicateRows) => {
    if (duplicateRows.length < 2) return;
    duplicateRows.forEach((row) => {
      errors[row.id] = { ...errors[row.id], from: "duplicateFrom" };
    });
  });

  return errors;
}
