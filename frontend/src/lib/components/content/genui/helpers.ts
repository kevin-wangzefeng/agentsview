import {
  compile,
  evaluate,
  initialState,
  toMarkdown,
  type Program,
} from "../../../vendor/paseo-genui-core/index.ts";
import type {
  Action,
  Binding,
  Diagnostic,
  UiNode,
  UiState,
  Value,
} from "../../../vendor/paseo-genui-core/types.ts";

export type Tone = "neutral" | "good" | "warn" | "bad" | "info";

export interface CompiledGenUi {
  program: Program | null;
  diagnostics: Diagnostic[];
  initial: Record<string, Value>;
}

export function compileGenUi(source: string): CompiledGenUi {
  const { program, diagnostics } = compile(source);
  if (!program) {
    return { program: null, diagnostics, initial: {} };
  }
  return {
    program,
    diagnostics,
    initial: initialState(program),
  };
}

export function evaluateGenUi(
  program: Program,
  state: UiState,
): { roots: UiNode[]; diagnostics: Diagnostic[] } {
  return evaluate(program, state);
}

export function nodeToMarkdown(node: UiNode): string {
  return toMarkdown([node]);
}

export function isUiNode(value: Value | undefined): value is UiNode {
  return (
    typeof value === "object" &&
    value !== null &&
    !Array.isArray(value) &&
    "kind" in value &&
    value.kind === "node"
  );
}

export function isBinding(value: Value | undefined): value is Binding {
  return (
    typeof value === "object" &&
    value !== null &&
    !Array.isArray(value) &&
    "kind" in value &&
    value.kind === "binding"
  );
}

export function isAction(value: Value | undefined): value is Action {
  return (
    typeof value === "object" &&
    value !== null &&
    !Array.isArray(value) &&
    "kind" in value &&
    value.kind === "action"
  );
}

export function asRecord(
  value: Value | undefined,
): Readonly<Record<string, Value>> | null {
  if (
    typeof value === "object" &&
    value !== null &&
    !Array.isArray(value) &&
    !isUiNode(value) &&
    !isBinding(value) &&
    !isAction(value)
  ) {
    return value as Readonly<Record<string, Value>>;
  }
  return null;
}

export function asArray(value: Value | undefined): readonly Value[] {
  return Array.isArray(value) ? value : [];
}

export function asNodes(value: Value | undefined): UiNode[] {
  if (isUiNode(value)) return [value];
  return asArray(value).filter(isUiNode);
}

export function asActions(value: Value | undefined): Action[] {
  if (isAction(value)) return [value];
  return asArray(value).filter(isAction);
}

export function asString(value: Value | undefined, fallback = ""): string {
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") {
    return String(value);
  }
  return fallback;
}

export function asNumber(value: Value | undefined, fallback = 0): number {
  if (typeof value === "number" && Number.isFinite(value)) return value;
  if (typeof value === "string") {
    const parsed = Number(value);
    if (Number.isFinite(parsed)) return parsed;
  }
  return fallback;
}

export function asBoolean(value: Value | undefined, fallback = false): boolean {
  return typeof value === "boolean" ? value : fallback;
}

export function asTone(value: Value | undefined, fallback: Tone = "neutral"): Tone {
  switch (value) {
    case "good":
    case "warn":
    case "bad":
    case "info":
    case "neutral":
      return value;
    default:
      return fallback;
  }
}

export interface SegmentedPart {
  label: string;
  value: number;
  tone: Tone;
  percent: number;
}

export function normalizeSegmentedParts(value: Value | undefined): SegmentedPart[] {
  const raw = asArray(value)
    .map((item) => {
      const rec = asRecord(item);
      if (!rec) return null;
      const num = asNumber(rec.value, NaN);
      if (!Number.isFinite(num) || num < 0) return null;
      return {
        label: asString(rec.label),
        value: num,
        tone: asTone(rec.tone, "neutral"),
      };
    })
    .filter((item): item is { label: string; value: number; tone: Tone } => item !== null);

  const total = raw.reduce((acc, part) => acc + part.value, 0);
  return raw.map((part) => ({
    ...part,
    percent: total > 0 ? (part.value / total) * 100 : 0,
  }));
}

export interface StepItem {
  title: string;
  detail: string;
  status: "done" | "current" | "blocked" | "pending";
}

export function normalizeSteps(value: Value | undefined): StepItem[] {
  return asArray(value).map((item) => {
    if (typeof item === "string") {
      return { title: item, detail: "", status: "pending" };
    }
    const rec = asRecord(item);
    if (!rec) {
      return { title: asString(item), detail: "", status: "pending" };
    }
    const rawStatus = asString(rec.status);
    const status: StepItem["status"] =
      rawStatus === "done" || rawStatus === "current" || rawStatus === "blocked"
        ? rawStatus
        : "pending";
    return {
      title: asString(rec.title),
      detail: asString(rec.detail),
      status,
    };
  });
}

export interface ListItem {
  title: string;
  detail: string;
  value: string;
  tone: Tone;
  icon: string;
}

export function normalizeListItems(value: Value | undefined): ListItem[] {
  return asArray(value).map((item) => {
    if (typeof item === "string") {
      return { title: item, detail: "", value: "", tone: "neutral", icon: "" };
    }
    const rec = asRecord(item);
    if (!rec) {
      return { title: asString(item), detail: "", value: "", tone: "neutral", icon: "" };
    }
    return {
      title: asString(rec.title),
      detail: asString(rec.detail),
      value: asString(rec.value),
      tone: asTone(rec.tone, "neutral"),
      icon: asString(rec.icon),
    };
  });
}

export interface TimelineItem {
  time: string;
  title: string;
  detail: string;
  tone: Tone;
}

export function normalizeTimelineItems(value: Value | undefined): TimelineItem[] {
  return asArray(value).map((item) => {
    const rec = asRecord(item);
    if (!rec) {
      return { time: "", title: asString(item), detail: "", tone: "neutral" };
    }
    return {
      time: asString(rec.time),
      title: asString(rec.title),
      detail: asString(rec.detail),
      tone: asTone(rec.tone, "neutral"),
    };
  });
}

export interface KeyValuePair {
  key: string;
  value: Value;
}

export function normalizeKeyValuePairs(value: Value | undefined): KeyValuePair[] {
  if (Array.isArray(value)) {
    return value
      .map((entry) => {
        if (Array.isArray(entry) && entry.length >= 2) {
          return { key: asString(entry[0]), value: entry[1] ?? "" };
        }
        return null;
      })
      .filter((entry): entry is KeyValuePair => entry !== null);
  }
  const rec = asRecord(value);
  if (rec) {
    return Object.entries(rec).map(([key, val]) => ({ key, value: val }));
  }
  return [];
}

export interface SourceLink {
  url: string;
  title: string;
  note: string;
}

export function normalizeSources(value: Value | undefined): SourceLink[] {
  return asArray(value)
    .map((item) => {
      if (typeof item === "string") {
        return { url: item, title: item, note: "" };
      }
      const rec = asRecord(item);
      if (rec) {
        const url = asString(rec.url);
        if (!url) return null;
        return {
          url,
          title: asString(rec.title) || url,
          note: asString(rec.note),
        };
      }
      return null;
    })
    .filter((item): item is SourceLink => item !== null && /^https?:\/\//i.test(item.url));
}

export function formatPercent(pct: number): string {
  if (pct >= 10 || Math.abs(pct - Math.round(pct)) < 0.05) {
    return `${Math.round(pct)}%`;
  }
  return `${pct.toFixed(1)}%`;
}
