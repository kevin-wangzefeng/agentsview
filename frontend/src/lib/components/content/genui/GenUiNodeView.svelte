<script lang="ts">
  import type { Action, UiNode, Value } from "../../../vendor/paseo-genui-core/types.ts";
  import { renderMarkdown } from "../../../utils/markdown.js";
  import { copyToClipboard } from "../../../utils/clipboard.js";
  import CodeBlock from "../CodeBlock.svelte";
  import MermaidBlock from "../MermaidBlock.svelte";
  import GenUiNodeView from "./GenUiNodeView.svelte";
  import {
    asActions,
    asArray,
    asBoolean,
    asNodes,
    asNumber,
    asString,
    asTone,
    formatPercent,
    isBinding,
    isUiNode,
    nodeToMarkdown,
    normalizeKeyValuePairs,
    normalizeListItems,
    normalizeSegmentedParts,
    normalizeSources,
    normalizeSteps,
    normalizeTimelineItems,
    type Tone,
  } from "./helpers.ts";

  interface Props {
    node: UiNode;
    onStateChange?: (name: string, value: Value) => void;
  }

  let { node, onStateChange }: Props = $props();

  let activeTab = $state(0);
  let copiedKey = $state<string | null>(null);
  let copyTimer: ReturnType<typeof setTimeout> | undefined;

  function markCopied(key: string) {
    clearTimeout(copyTimer);
    copiedKey = key;
    copyTimer = setTimeout(() => {
      if (copiedKey === key) copiedKey = null;
    }, 1500);
  }

  async function handleCopyText(text: string, key: string) {
    const ok = await copyToClipboard(text);
    if (ok) markCopied(key);
  }

  function runActions(actions: Action[], fallbackCopy: string, key: string) {
    if (actions.length === 0) {
      if (fallbackCopy) void handleCopyText(fallbackCopy, key);
      return;
    }
    for (const action of actions) {
      if (action.type === "set") {
        onStateChange?.(action.name, action.value);
      } else if (action.type === "copy") {
        void handleCopyText(action.text, key);
      } else if (action.type === "openUrl") {
        if (/^https?:\/\//i.test(action.url)) {
          window.open(action.url, "_blank", "noopener,noreferrer");
        }
      } else if (action.type === "send" || action.type === "queue") {
        void handleCopyText(action.text, key);
      }
    }
  }

  function toneClass(tone: Tone): string {
    return `tone-${tone}`;
  }
</script>

{#if node.type === "Card"}
  {@const title = asString(node.props.title)}
  {@const children = asNodes(node.props.children)}
  <section class="genui-card">
    {#if title}
      <header class="genui-card-header">{title}</header>
    {/if}
    <div class="genui-card-body">
      {#each children as child (child.key)}
        <GenUiNodeView node={child} {onStateChange} />
      {/each}
    </div>
  </section>

{:else if node.type === "Row"}
  {@const children = asNodes(node.props.children)}
  <div class="genui-row">
    {#each children as child (child.key)}
      <div class="genui-row-item">
        <GenUiNodeView node={child} {onStateChange} />
      </div>
    {/each}
  </div>

{:else if node.type === "Stack"}
  {@const children = asNodes(node.props.children)}
  <div class="genui-stack">
    {#each children as child (child.key)}
      <GenUiNodeView node={child} {onStateChange} />
    {/each}
  </div>

{:else if node.type === "Grid"}
  {@const children = asNodes(node.props.children)}
  {@const cols = Math.max(1, Math.min(6, Math.round(asNumber(node.props.columns, 2))))}
  <div class="genui-grid" style:--genui-grid-cols={cols}>
    {#each children as child (child.key)}
      <GenUiNodeView node={child} {onStateChange} />
    {/each}
  </div>

{:else if node.type === "Carousel"}
  {@const children = asNodes(node.props.children)}
  <div class="genui-carousel">
    {#each children as child (child.key)}
      <div class="genui-carousel-item">
        <GenUiNodeView node={child} {onStateChange} />
      </div>
    {/each}
  </div>

{:else if node.type === "Tabs"}
  {@const labels = asArray(node.props.labels).map((item) => asString(item))}
  {@const children = asNodes(node.props.children)}
  {@const safeIndex = activeTab < children.length ? activeTab : 0}
  <div class="genui-tabs">
    <!-- kit-ui-check-ignore: dynamic GenUI DSL tablist with arbitrary nested node panels -->
    <div class="genui-tab-bar" role="tablist">
      {#each labels as label, idx (idx)}
        <button
          type="button"
          role="tab"
          class="genui-tab-btn"
          class:active={idx === safeIndex}
          aria-selected={idx === safeIndex}
          onclick={() => { activeTab = idx; }}
        >
          {label}
        </button>
      {/each}
    </div>
    {#if children[safeIndex]}
      <div class="genui-tab-panel" role="tabpanel">
        <GenUiNodeView node={children[safeIndex]} {onStateChange} />
      </div>
    {/if}
  </div>

{:else if node.type === "Details"}
  {@const title = asString(node.props.title)}
  {@const children = asNodes(node.props.children)}
  {@const open = asBoolean(node.props.open, false)}
  <!-- kit-ui-check-ignore: native disclosure for GenUI Details() DSL component -->
  <details class="genui-details" {open}>
    <summary class="genui-details-summary">{title}</summary>
    <div class="genui-details-body">
      {#each children as child (child.key)}
        <GenUiNodeView node={child} {onStateChange} />
      {/each}
    </div>
  </details>

{:else if node.type === "Divider"}
  <hr class="genui-divider" />

{:else if node.type === "Metric"}
  {@const label = asString(node.props.label)}
  {@const value = asString(node.props.value)}
  {@const note = asString(node.props.note)}
  {@const tone = asTone(node.props.tone, "neutral")}
  <div class="genui-metric {toneClass(tone)}">
    <div class="genui-metric-label">{label}</div>
    <div class="genui-metric-value">{value}</div>
    {#if note}
      <div class="genui-metric-note">{note}</div>
    {/if}
  </div>

{:else if node.type === "Badge"}
  {@const text = asString(node.props.text)}
  {@const tone = asTone(node.props.tone, "neutral")}
  <span class="genui-badge {toneClass(tone)}">{text}</span>

{:else if node.type === "Callout"}
  {@const title = asString(node.props.title)}
  {@const text = asString(node.props.text)}
  {@const tone = asTone(node.props.tone, "info")}
  <div class="genui-callout {toneClass(tone)}">
    {#if title}
      <div class="genui-callout-title">{title}</div>
    {/if}
    <div class="genui-markdown">{@html renderMarkdown(text)}</div>
  </div>

{:else if node.type === "Text"}
  {@const text = asString(node.props.text)}
  {@const tone = asTone(node.props.tone, "neutral")}
  <div class="genui-text genui-markdown {toneClass(tone)}">
    {@html renderMarkdown(text)}
  </div>

{:else if node.type === "Draft"}
  {@const title = asString(node.props.title)}
  {@const markdown = asString(node.props.markdown)}
  {@const copyId = `draft-${node.key}`}
  <div class="genui-draft">
    <div class="genui-draft-header">
      <span class="genui-draft-title">{title || "Draft"}</span>
      <button
        type="button"
        class="genui-mini-btn"
        onclick={() => handleCopyText(markdown, copyId)}
      >
        {copiedKey === copyId ? "Copied" : "Copy"}
      </button>
    </div>
    <div class="genui-draft-body genui-markdown">
      {@html renderMarkdown(markdown)}
    </div>
  </div>

{:else if node.type === "KeyValue"}
  {@const pairs = normalizeKeyValuePairs(node.props.pairs)}
  <dl class="genui-kv">
    {#each pairs as pair, idx (idx)}
      <dt class="genui-kv-key">{pair.key}</dt>
      <dd class="genui-kv-val">
        {#if isUiNode(pair.value)}
          <GenUiNodeView node={pair.value} {onStateChange} />
        {:else}
          {asString(pair.value)}
        {/if}
      </dd>
    {/each}
  </dl>

{:else if node.type === "File"}
  {@const path = asString(node.props.path)}
  {@const line = asString(node.props.line)}
  <code class="genui-file">{path}{line ? `:${line}` : ""}</code>

{:else if node.type === "Code"}
  <CodeBlock
    content={asString(node.props.code)}
    language={asString(node.props.language) || undefined}
  />

{:else if node.type === "Diagram"}
  <MermaidBlock content={asString(node.props.mermaid)} />

{:else if node.type === "Sources"}
  {@const links = normalizeSources(node.props.links)}
  <div class="genui-sources">
    {#each links as link (link.url)}
      <a
        class="genui-source-chip"
        href={link.url}
        target="_blank"
        rel="noopener noreferrer"
        title={link.note || link.url}
      >
        {link.title}
      </a>
    {/each}
  </div>

{:else if node.type === "SegmentedBar"}
  {@const parts = normalizeSegmentedParts(node.props.parts)}
  {@const unit = asString(node.props.unit)}
  <div class="genui-segmented">
    <div class="genui-segmented-track">
      {#each parts as part, idx (idx)}
        {#if part.percent > 0}
          <div
            class="genui-segmented-fill {toneClass(part.tone)}"
            style:width="{part.percent}%"
            title="{part.label}: {part.value}{unit ? ` ${unit}` : ''} ({formatPercent(part.percent)})"
          ></div>
        {/if}
      {/each}
    </div>
    <div class="genui-segmented-legend">
      {#each parts as part, idx (idx)}
        <div class="genui-segmented-legend-item">
          <span class="genui-dot {toneClass(part.tone)}"></span>
          <span class="genui-segmented-label">{part.label}</span>
          <span class="genui-segmented-val">
            {part.value}{unit ? ` ${unit}` : ""} ({formatPercent(part.percent)})
          </span>
        </div>
      {/each}
    </div>
  </div>

{:else if node.type === "Progress"}
  {@const value = asNumber(node.props.value, 0)}
  {@const max = Math.max(1, asNumber(node.props.max, 100))}
  {@const pct = Math.max(0, Math.min(100, (value / max) * 100))}
  {@const label = asString(node.props.label)}
  {@const tone = asTone(node.props.tone, "info")}
  <div class="genui-progress">
    <div class="genui-progress-header">
      <span>{label}</span>
      <span class="genui-progress-pct">{formatPercent(pct)}</span>
    </div>
    <div class="genui-progress-track">
      <div class="genui-progress-fill {toneClass(tone)}" style:width="{pct}%"></div>
    </div>
  </div>

{:else if node.type === "Table"}
  {@const columns = asArray(node.props.columns).map((col) => asString(col))}
  {@const rows = asArray(node.props.rows).map((row) => asArray(row))}
  <div class="genui-table-wrap">
    <table class="genui-table">
      {#if columns.length > 0}
        <!-- kit-ui-check-ignore: static read-only GenUI Table() DSL columns -->
        <thead>
          <tr>
            {#each columns as col, idx (idx)}
              <th>{col}</th><!-- kit-ui-check-ignore: static read-only GenUI Table() DSL column header -->
            {/each}
          </tr>
        </thead>
      {/if}
      <tbody>
        {#each rows as row, rowIdx (rowIdx)}
          <tr>
            {#each row as cell, cellIdx (cellIdx)}
              <td>
                {#if isUiNode(cell)}
                  <GenUiNodeView node={cell} {onStateChange} />
                {:else}
                  {asString(cell)}
                {/if}
              </td>
            {/each}
          </tr>
        {/each}
      </tbody>
    </table>
  </div>

{:else if node.type === "Steps"}
  {@const items = normalizeSteps(node.props.items)}
  <ol class="genui-steps">
    {#each items as item, idx (idx)}
      <li class="genui-step status-{item.status}">
        <span class="genui-step-marker" aria-hidden="true">
          {#if item.status === "done"}✓{:else if item.status === "blocked"}!{:else}{idx + 1}{/if}
        </span>
        <div class="genui-step-content">
          <div class="genui-step-title">{item.title}</div>
          {#if item.detail}
            <div class="genui-step-detail">{item.detail}</div>
          {/if}
        </div>
      </li>
    {/each}
  </ol>

{:else if node.type === "List"}
  {@const items = normalizeListItems(node.props.items)}
  <ul class="genui-list">
    {#each items as item, idx (idx)}
      <li class="genui-list-item">
        <span class="genui-dot {toneClass(item.tone)}"></span>
        <div class="genui-list-body">
          <div class="genui-list-title">{item.title}</div>
          {#if item.detail}
            <div class="genui-list-detail">{item.detail}</div>
          {/if}
        </div>
        {#if item.value}
          <span class="genui-badge {toneClass(item.tone)}">{item.value}</span>
        {/if}
      </li>
    {/each}
  </ul>

{:else if node.type === "Timeline"}
  {@const items = normalizeTimelineItems(node.props.items)}
  <ul class="genui-timeline">
    {#each items as item, idx (idx)}
      <li class="genui-timeline-item">
        <span class="genui-dot {toneClass(item.tone)}"></span>
        <div class="genui-timeline-body">
          <div class="genui-timeline-head">
            {#if item.time}
              <span class="genui-timeline-time">{item.time}</span>
            {/if}
            <span class="genui-timeline-title">{item.title}</span>
          </div>
          {#if item.detail}
            <div class="genui-timeline-detail">{item.detail}</div>
          {/if}
        </div>
      </li>
    {/each}
  </ul>

{:else if node.type === "FollowUps"}
  {@const prompts = asArray(node.props.prompts).map((item) => asString(item)).filter(Boolean)}
  <div class="genui-followups">
    <div class="genui-followups-label">Follow-ups (click to copy)</div>
    <div class="genui-followups-list">
      {#each prompts as prompt, idx (idx)}
        {@const copyId = `followup-${node.key}-${idx}`}
        <button
          type="button"
          class="genui-followup-chip"
          title="Copy follow-up prompt"
          onclick={() => handleCopyText(prompt, copyId)}
        >
          <span>{prompt}</span>
          {#if copiedKey === copyId}
            <span class="genui-copied-tag">Copied</span>
          {/if}
        </button>
      {/each}
    </div>
  </div>

{:else if node.type === "Button"}
  {@const label = asString(node.props.label)}
  {@const variant = asString(node.props.variant, "secondary")}
  {@const actions = asActions(node.props.action)}
  {@const copyId = `btn-${node.key}`}
  <button
    type="button"
    class="genui-btn variant-{variant}"
    onclick={() => runActions(actions, label, copyId)}
  >
    {copiedKey === copyId ? "Copied" : label}
  </button>

{:else if node.type === "Choice" && isBinding(node.props.value)}
  {@const binding = node.props.value}
  {@const options = asArray(node.props.options).map((o) => asString(o))}
  {@const label = asString(node.props.label)}
  <div class="genui-control">
    {#if label}<span class="genui-control-label">{label}</span>{/if}
    <div class="genui-choice-group">
      {#each options as option (option)}
        <button
          type="button"
          class="genui-choice-btn"
          class:active={asString(binding.value) === option}
          onclick={() => onStateChange?.(binding.name, option)}
        >
          {option}
        </button>
      {/each}
    </div>
  </div>

{:else if node.type === "Toggle" && isBinding(node.props.value)}
  {@const binding = node.props.value}
  {@const label = asString(node.props.label)}
  {@const checked = binding.value === true}
  <label class="genui-toggle">
    <!-- kit-ui-check-ignore: lightweight local state binding for GenUI Toggle() DSL -->
    <input
      type="checkbox"
      {checked}
      onchange={(e) => onStateChange?.(binding.name, e.currentTarget.checked)}
    />
    <span>{label}</span>
  </label>

{:else if node.type === "Slider" && isBinding(node.props.value)}
  {@const binding = node.props.value}
  {@const label = asString(node.props.label)}
  {@const min = asNumber(node.props.min, 0)}
  {@const max = asNumber(node.props.max, 100)}
  {@const step = asNumber(node.props.step, 1)}
  {@const current = asNumber(binding.value, min)}
  <label class="genui-slider">
    <span class="genui-control-label">{label}: <strong>{current}</strong></span>
    <input
      type="range"
      {min}
      {max}
      {step}
      value={current}
      oninput={(e) => onStateChange?.(binding.name, Number(e.currentTarget.value))}
    />
  </label>

{:else if node.type === "Error"}
  <div class="genui-callout tone-bad">
    <div class="genui-callout-title">GenUI Error</div>
    <div>{asString(node.props.message)}</div>
  </div>

{:else if node.type === "Loading"}
  <div class="genui-callout tone-neutral">
    <div>External file not available offline: <code>{asString(node.props.path)}</code></div>
  </div>

{:else}
  {@const md = nodeToMarkdown(node)}
  {#if md.trim()}
    <div class="genui-fallback genui-markdown">
      {@html renderMarkdown(md)}
    </div>
  {/if}
{/if}

<style>
  /* Semantic tone variables mapped onto AgentsView / kit-ui tokens */
  .tone-neutral {
    --genui-tone: var(--text-muted);
    --genui-tone-bg: color-mix(in srgb, var(--text-muted) 10%, var(--bg-surface));
    --genui-tone-border: color-mix(in srgb, var(--text-muted) 25%, var(--border-default));
  }
  .tone-info {
    --genui-tone: var(--accent-blue);
    --genui-tone-bg: color-mix(in srgb, var(--accent-blue) 10%, var(--bg-surface));
    --genui-tone-border: color-mix(in srgb, var(--accent-blue) 32%, var(--border-default));
  }
  .tone-good {
    --genui-tone: var(--accent-green);
    --genui-tone-bg: color-mix(in srgb, var(--accent-green) 11%, var(--bg-surface));
    --genui-tone-border: color-mix(in srgb, var(--accent-green) 34%, var(--border-default));
  }
  .tone-warn {
    --genui-tone: var(--accent-amber);
    --genui-tone-bg: color-mix(in srgb, var(--accent-amber) 12%, var(--bg-surface));
    --genui-tone-border: color-mix(in srgb, var(--accent-amber) 36%, var(--border-default));
  }
  .tone-bad {
    --genui-tone: var(--accent-red);
    --genui-tone-bg: color-mix(in srgb, var(--accent-red) 10%, var(--bg-surface));
    --genui-tone-border: color-mix(in srgb, var(--accent-red) 34%, var(--border-default));
  }

  .genui-card {
    border: 1px solid var(--border-default);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    overflow: hidden;
  }
  .genui-card-header {
    padding: 10px 14px;
    font-size: 14px;
    font-weight: 600;
    color: var(--text-primary);
    background: var(--bg-inset);
    border-bottom: 1px solid var(--border-muted);
  }
  .genui-card-body {
    padding: 12px 14px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .genui-row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .genui-row-item {
    flex: 1 1 160px;
    min-width: 0;
  }

  .genui-stack {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .genui-grid {
    display: grid;
    grid-template-columns: repeat(var(--genui-grid-cols, 2), minmax(0, 1fr));
    gap: 8px;
  }

  .genui-carousel {
    display: flex;
    gap: 8px;
    overflow-x: auto;
    padding-bottom: 4px;
  }
  .genui-carousel-item {
    flex: 0 0 260px;
  }

  /* Metric */
  .genui-metric {
    height: 100%;
    padding: 10px 12px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--genui-tone-border);
    border-top: 2px solid var(--genui-tone);
    background: var(--genui-tone-bg);
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .genui-metric-label {
    font-size: 11px;
    font-weight: 500;
    color: var(--text-secondary);
  }
  .genui-metric-value {
    font-size: 19px;
    font-weight: 700;
    line-height: 1.2;
    font-variant-numeric: tabular-nums;
    color: var(--text-primary);
  }
  .genui-metric-note {
    font-size: 11px;
    color: var(--text-muted);
    line-height: 1.35;
  }

  /* Badge */
  .genui-badge {
    display: inline-flex;
    align-items: center;
    padding: 2px 8px;
    border-radius: 999px;
    font-size: 11px;
    font-weight: 600;
    line-height: 1.4;
    white-space: nowrap;
    color: var(--genui-tone);
    background: var(--genui-tone-bg);
    border: 1px solid var(--genui-tone-border);
  }

  /* Callout */
  .genui-callout {
    padding: 10px 12px;
    border-radius: var(--radius-sm);
    border-start-start-radius: 0;
    border-end-start-radius: 0;
    border: 1px solid var(--genui-tone-border);
    border-left: 3px solid var(--genui-tone);
    background: var(--genui-tone-bg);
    font-size: 13px;
    line-height: 1.55;
    color: var(--text-primary);
  }
  .genui-callout-title {
    font-weight: 600;
    margin-bottom: 4px;
    color: var(--genui-tone);
  }

  /* Text */
  .genui-text {
    font-size: 13px;
    line-height: 1.6;
    color: var(--text-secondary);
  }
  .genui-text.tone-bad,
  .genui-text.tone-warn,
  .genui-text.tone-good,
  .genui-text.tone-info {
    color: var(--genui-tone);
  }

  /* SegmentedBar */
  .genui-segmented {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .genui-segmented-track {
    display: flex;
    width: 100%;
    height: 10px;
    border-radius: 999px;
    overflow: hidden;
    background: var(--bg-inset);
    gap: 2px;
  }
  .genui-segmented-fill {
    height: 100%;
    min-width: 3px;
    background: var(--genui-tone);
  }
  .genui-segmented-legend {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 12px;
    font-size: 12px;
  }
  .genui-segmented-legend-item {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--text-secondary);
  }
  .genui-segmented-label {
    color: var(--text-primary);
  }
  .genui-segmented-val {
    font-variant-numeric: tabular-nums;
    color: var(--text-muted);
  }
  .genui-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    flex-shrink: 0;
    background: var(--genui-tone);
  }

  /* Tabs */
  .genui-tabs {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .genui-tab-bar {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    border-bottom: 1px solid var(--border-muted);
    padding-bottom: 6px;
  }
  .genui-tab-btn {
    padding: 5px 10px;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    font-size: 12px;
    font-weight: 500;
    cursor: pointer;
    transition: background-color 0.12s ease, color 0.12s ease, border-color 0.12s ease;
  }
  .genui-tab-btn:hover {
    background: var(--bg-inset);
    color: var(--text-primary);
  }
  .genui-tab-btn.active {
    background: color-mix(in srgb, var(--accent-blue) 12%, var(--bg-surface));
    border-color: color-mix(in srgb, var(--accent-blue) 35%, var(--border-default));
    color: var(--accent-blue);
    font-weight: 600;
  }

  /* Details */
  /* kit-ui-check-ignore: GenUI DSL Details() inset container */
  .genui-details {
    border: 1px solid var(--border-muted);
    border-radius: var(--radius-sm);
    background: var(--bg-inset);
  }
  .genui-details-summary {
    padding: 8px 12px;
    font-size: 13px;
    font-weight: 500;
    cursor: pointer;
    color: var(--text-primary);
  }
  .genui-details-body {
    padding: 0 12px 10px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .genui-divider {
    border: none;
    border-top: 1px solid var(--border-muted);
    margin: 2px 0;
  }

  /* Table */
  .genui-table-wrap {
    overflow-x: auto;
    border: 1px solid var(--border-muted);
    border-radius: var(--radius-sm);
  }
  .genui-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12.5px;
    line-height: 1.45;
  }
  .genui-table th,
  .genui-table td {
    padding: 7px 10px;
    text-align: left;
    border-bottom: 1px solid var(--border-muted);
    vertical-align: middle;
  }
  .genui-table th {
    background: var(--bg-inset);
    color: var(--text-secondary);
    font-weight: 600;
    white-space: nowrap;
  }
  .genui-table tbody tr:last-child td {
    border-bottom: none;
  }
  .genui-table tbody tr:hover td {
    background: color-mix(in srgb, var(--bg-inset) 55%, transparent);
  }

  /* Steps */
  .genui-steps {
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  /* kit-ui-check-ignore: GenUI DSL Steps() row container */
  .genui-step {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 8px 10px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-muted);
    background: var(--bg-inset);
  }
  .genui-step-marker {
    width: 22px;
    height: 22px;
    border-radius: 50%;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    font-size: 11px;
    font-weight: 700;
    flex-shrink: 0;
    background: color-mix(in srgb, var(--text-muted) 15%, var(--bg-surface));
    color: var(--text-secondary);
  }
  .genui-step.status-current .genui-step-marker {
    background: color-mix(in srgb, var(--accent-blue) 16%, var(--bg-surface));
    color: var(--accent-blue);
  }
  .genui-step.status-done .genui-step-marker {
    background: color-mix(in srgb, var(--accent-green) 16%, var(--bg-surface));
    color: var(--accent-green);
  }
  .genui-step.status-blocked .genui-step-marker {
    background: color-mix(in srgb, var(--accent-red) 16%, var(--bg-surface));
    color: var(--accent-red);
  }
  .genui-step-content {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .genui-step-title {
    font-size: 13px;
    font-weight: 600;
    color: var(--text-primary);
  }
  .genui-step-detail {
    font-size: 12.5px;
    line-height: 1.5;
    color: var(--text-secondary);
  }

  /* List */
  .genui-list {
    list-style: none;
    display: flex;
    flex-direction: column;
    border: 1px solid var(--border-muted);
    border-radius: var(--radius-sm);
    overflow: hidden;
  }
  .genui-list-item {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 12px;
    border-bottom: 1px solid var(--border-muted);
    background: var(--bg-surface);
  }
  .genui-list-item:last-child {
    border-bottom: none;
  }
  .genui-list-body {
    flex: 1 1 auto;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .genui-list-title {
    font-size: 13px;
    font-weight: 500;
    color: var(--text-primary);
  }
  .genui-list-detail {
    font-size: 12px;
    color: var(--text-secondary);
    word-break: break-word;
  }

  /* Timeline */
  .genui-timeline {
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .genui-timeline-item {
    display: flex;
    align-items: flex-start;
    gap: 8px;
  }
  .genui-timeline-item .genui-dot {
    margin-top: 5px;
  }
  .genui-timeline-head {
    display: flex;
    gap: 8px;
    align-items: baseline;
    flex-wrap: wrap;
  }
  .genui-timeline-time {
    font-family: var(--font-mono);
    font-size: 11px;
    color: var(--text-muted);
  }
  .genui-timeline-title {
    font-size: 13px;
    font-weight: 500;
    color: var(--text-primary);
  }
  .genui-timeline-detail {
    font-size: 12px;
    color: var(--text-secondary);
    margin-top: 2px;
  }

  /* Progress */
  .genui-progress {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .genui-progress-header {
    display: flex;
    justify-content: space-between;
    font-size: 12px;
    color: var(--text-secondary);
  }
  .genui-progress-pct {
    font-variant-numeric: tabular-nums;
    font-weight: 600;
  }
  .genui-progress-track {
    height: 8px;
    border-radius: 999px;
    background: var(--bg-inset);
    overflow: hidden;
  }
  .genui-progress-fill {
    height: 100%;
    background: var(--genui-tone);
  }

  /* KeyValue */
  .genui-kv {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 6px 12px;
    font-size: 12.5px;
  }
  .genui-kv-key {
    color: var(--text-muted);
    font-weight: 500;
  }
  .genui-kv-val {
    color: var(--text-primary);
  }

  /* Draft */
  .genui-draft {
    border: 1px solid var(--border-default);
    border-radius: var(--radius-sm);
    background: var(--bg-inset);
    overflow: hidden;
  }
  .genui-draft-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 6px 10px;
    border-bottom: 1px solid var(--border-muted);
  }
  .genui-draft-title {
    font-size: 12px;
    font-weight: 600;
    color: var(--text-secondary);
  }
  .genui-draft-body {
    padding: 10px 12px;
    font-size: 13px;
  }

  /* Sources & FollowUps */
  .genui-sources {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .genui-source-chip {
    display: inline-flex;
    align-items: center;
    padding: 3px 9px;
    border-radius: 999px;
    border: 1px solid var(--border-default);
    background: var(--bg-inset);
    color: var(--accent-blue);
    font-size: 12px;
    text-decoration: none;
  }
  .genui-source-chip:hover {
    text-decoration: underline;
  }

  .genui-followups {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding-top: 6px;
    border-top: 1px solid var(--border-muted);
  }
  .genui-followups-label {
    font-size: 11px;
    font-weight: 500;
    color: var(--text-muted);
  }
  .genui-followups-list {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .genui-followup-chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 5px 10px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-default);
    background: var(--bg-inset);
    color: var(--text-primary);
    font-size: 12px;
    text-align: left;
    cursor: pointer;
  }
  .genui-followup-chip:hover {
    border-color: var(--accent-blue);
    color: var(--accent-blue);
  }
  .genui-copied-tag {
    font-size: 10px;
    font-weight: 600;
    color: var(--accent-green);
  }

  /* Controls */
  .genui-btn,
  .genui-mini-btn,
  .genui-choice-btn {
    padding: 5px 10px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-default);
    background: var(--bg-inset);
    color: var(--text-primary);
    font-size: 12px;
    font-weight: 500;
    cursor: pointer;
  }
  .genui-btn.variant-primary {
    background: color-mix(in srgb, var(--accent-blue) 16%, var(--bg-surface));
    border-color: color-mix(in srgb, var(--accent-blue) 45%, var(--border-default));
    color: var(--accent-blue);
  }
  .genui-btn.variant-destructive {
    background: color-mix(in srgb, var(--accent-red) 14%, var(--bg-surface));
    border-color: color-mix(in srgb, var(--accent-red) 45%, var(--border-default));
    color: var(--accent-red);
  }
  .genui-control {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .genui-control-label {
    font-size: 12px;
    color: var(--text-secondary);
  }
  .genui-choice-group {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }
  .genui-choice-btn.active {
    background: color-mix(in srgb, var(--accent-blue) 14%, var(--bg-surface));
    border-color: var(--accent-blue);
    color: var(--accent-blue);
  }
  .genui-toggle {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12.5px;
    color: var(--text-primary);
    cursor: pointer;
  }
  .genui-slider {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .genui-file {
    font-family: var(--font-mono);
    font-size: 12px;
    padding: 1px 5px;
    border-radius: var(--radius-sm);
    background: var(--bg-inset);
    color: var(--text-primary);
  }

  /* kit-ui-check-ignore: GenUI DSL markdown fallback container */
  .genui-fallback {
    padding: 8px 10px;
    border-radius: var(--radius-sm);
    background: var(--bg-inset);
    border: 1px solid var(--border-muted);
    font-size: 12.5px;
  }

  .genui-markdown :global(p) {
    margin: 0.35em 0;
  }
  .genui-markdown :global(p:first-child) {
    margin-top: 0;
  }
  .genui-markdown :global(p:last-child) {
    margin-bottom: 0;
  }
  .genui-markdown :global(table) {
    border-collapse: collapse;
    margin: 0.4em 0;
    width: 100%;
    font-size: 12.5px;
  }
  .genui-markdown :global(th),
  .genui-markdown :global(td) {
    border: 1px solid var(--border-muted);
    padding: 5px 8px;
    text-align: left;
  }
  .genui-markdown :global(th) {
    background: var(--bg-inset);
  }
</style>
