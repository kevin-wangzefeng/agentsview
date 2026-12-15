<script lang="ts">
  import { onMount } from "svelte";
  import { Button, Modal, SegmentedControl, TextInput, showFlash } from "@kenn-io/kit-ui";
  import { formatDateTime } from "../../i18n/index.js";
  import { formatCount } from "../../utils/format.js";
  import { favoriteProjects } from "../../stores/favoriteProjects.svelte.js";
  import { sessions } from "../../stores/sessions.svelte.js";
  import { sync } from "../../stores/sync.svelte.js";
  import { ui } from "../../stores/ui.svelte.js";
  import { fpText } from "../../utils/favoriteProjectsI18n.js";
  import { StarIcon, TrashIcon, PlusIcon } from "../../icons.js";

  let addQuery = $state("");
  let pendingAdd = $state<Set<string>>(new Set());
  let busy = $state(false);

  const readOnly = $derived(sync.readOnly);

  const sortOptions = $derived([
    { value: "recent", label: fpText.sortRecent() },
    { value: "sessions", label: fpText.sortSessions() },
  ]);

  const availableProjects = $derived.by(() => {
    const favSet = favoriteProjects.names;
    const needle = addQuery.trim().toLowerCase();
    return sessions.projects
      .filter((p) => p.name !== "" && !favSet.has(p.name))
      .filter((p) => !needle || p.name.toLowerCase().includes(needle))
      .sort((a, b) => b.session_count - a.session_count || a.name.localeCompare(b.name));
  });

  onMount(() => {
    void favoriteProjects.refresh({
      includeOneShot: sessions.filters.includeOneShot,
      includeAutomated: sessions.filters.includeAutomated,
    });
  });

  function togglePending(name: string) {
    const next = new Set(pendingAdd);
    if (next.has(name)) next.delete(name);
    else next.add(name);
    pendingAdd = next;
  }

  async function handleAddSelected() {
    if (readOnly || pendingAdd.size === 0 || busy) return;
    busy = true;
    try {
      await favoriteProjects.bulkUpdate([...pendingAdd], []);
      pendingAdd = new Set();
      addQuery = "";
    } catch {
      if (favoriteProjects.error) {
        showFlash(favoriteProjects.error, { tone: "danger" });
      }
    } finally {
      busy = false;
    }
  }

  async function handleRemove(name: string) {
    if (readOnly || busy) return;
    busy = true;
    try {
      await favoriteProjects.remove(name);
    } catch {
      if (favoriteProjects.error) {
        showFlash(favoriteProjects.error, { tone: "danger" });
      }
    } finally {
      busy = false;
    }
  }

  async function handleCleanupStale() {
    if (readOnly || busy || favoriteProjects.staleNames.length === 0) return;
    busy = true;
    try {
      await favoriteProjects.cleanupStale();
    } catch {
      if (favoriteProjects.error) {
        showFlash(favoriteProjects.error, { tone: "danger" });
      }
    } finally {
      busy = false;
    }
  }

  function fmtActivity(ts?: string): string {
    if (!ts) return "—";
    const d = new Date(ts);
    if (Number.isNaN(d.getTime())) return "—";
    return formatDateTime(d, { month: "short", day: "numeric" });
  }
</script>

<Modal
  ariaLabel={fpText.modalTitle()}
  closeLabel={fpText.close()}
  width="560px"
  onclose={() => (ui.activeModal = null)}
>
  <div class="fp-modal">
    <div class="fp-header">
      <div class="fp-title-row">
        <StarIcon class="fp-title-star" size="16" fill="currentColor" aria-hidden="true" />
        <h2 class="fp-title">{fpText.modalTitle()}</h2>
      </div>
      <p class="fp-subtitle">{fpText.modalSubtitle()}</p>
    </div>

    {#if readOnly}
      <div class="fp-readonly-banner">{fpText.readOnlyHint()}</div>
    {/if}

    <div class="fp-toolbar">
      <div class="fp-sort">
        <span class="fp-sort-label">{fpText.sortLabel()}</span>
        <SegmentedControl
          options={sortOptions}
          value={favoriteProjects.sortBy}
          ariaLabel={fpText.sortLabel()}
          onchange={(v) => {
            if (v === "recent" || v === "sessions") {
              void favoriteProjects.setSort(v);
            }
          }}
        />
      </div>

      {#if !readOnly && favoriteProjects.staleNames.length > 0}
        <Button
          size="sm"
          disabled={busy}
          onclick={handleCleanupStale}
        >
          <TrashIcon size="12" aria-hidden="true" />
          <span>{fpText.cleanStale(favoriteProjects.staleNames.length)}</span>
        </Button>
      {/if}
    </div>

    <div class="fp-section">
      {#if favoriteProjects.items.length === 0}
        <div class="fp-empty">{fpText.noFavoritesYet()}</div>
      {:else}
        <div class="fp-fav-list">
          {#each favoriteProjects.items as item (item.name)}
            <div class="fp-fav-row">
              <StarIcon class="row-star" size="13" fill="currentColor" aria-hidden="true" />
              <span class="row-name" title={item.name}>{item.name}</span>
              {#if item.stale}
                <span class="row-stale">{fpText.staleBadge()}</span>
              {:else}
                <span class="row-meta">{formatCount(item.session_count)}</span>
                <span class="row-date">{fmtActivity(item.last_activity)}</span>
              {/if}
              {#if !readOnly}
                <button
                  type="button"
                  class="row-remove"
                  disabled={busy}
                  title={fpText.unstarProject(item.name)}
                  aria-label={fpText.unstarProject(item.name)}
                  onclick={() => handleRemove(item.name)}
                >
                  <TrashIcon size="12" aria-hidden="true" />
                </button>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>

    {#if !readOnly}
      <div class="fp-add-section">
        <div class="fp-add-controls">
          <TextInput
            bind:value={addQuery}
            placeholder={fpText.addSearchPlaceholder()}
          />
          <Button
            size="sm"
            disabled={busy || pendingAdd.size === 0}
            onclick={handleAddSelected}
          >
            <PlusIcon size="12" aria-hidden="true" />
            <span>{fpText.addSelected(pendingAdd.size)}</span>
          </Button>
        </div>

        <div class="fp-add-list">
          {#if availableProjects.length === 0}
            <div class="fp-empty-small">{fpText.noMatchingAdd()}</div>
          {:else}
            {#each availableProjects.slice(0, 60) as proj (proj.name)}
              {@const checked = pendingAdd.has(proj.name)}
              <label class="fp-add-row" class:checked>
                <input
                  type="checkbox"
                  {checked}
                  onchange={() => togglePending(proj.name)}
                />
                <span class="row-name" title={proj.name}>{proj.name}</span>
                <span class="row-meta">{formatCount(proj.session_count)}</span>
              </label>
            {/each}
          {/if}
        </div>
      </div>
    {/if}
  </div>
</Modal>

<style>
  .fp-modal {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .fp-title-row {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .fp-title-row :global(.fp-title-star) {
    color: var(--accent-amber, #f59e0b);
  }

  .fp-title {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .fp-subtitle {
    margin: 4px 0 0;
    font-size: 12px;
    color: var(--text-muted);
  }

  .fp-readonly-banner {
    padding: 8px 10px;
    border-radius: var(--radius-sm, 6px);
    background: var(--bg-inset);
    color: var(--text-secondary);
    font-size: 12px;
  }

  .fp-toolbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }

  .fp-sort {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .fp-sort-label {
    font-size: 12px;
    color: var(--text-secondary);
  }

  .fp-section {
    border: 1px solid var(--border-muted);
    border-radius: var(--radius-sm, 6px);
    overflow: hidden;
  }

  .fp-fav-list {
    max-height: 210px;
    overflow-y: auto;
  }

  .fp-fav-row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 7px 10px;
    font-size: 12px;
    border-bottom: 1px solid var(--border-muted);
  }

  .fp-fav-row:last-child {
    border-bottom: none;
  }

  .fp-fav-row :global(.row-star) {
    color: var(--accent-amber, #f59e0b);
    flex-shrink: 0;
  }

  .row-name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-primary);
  }

  .row-meta {
    font-size: 11px;
    color: var(--text-muted);
    flex-shrink: 0;
  }

  .row-date {
    font-size: 11px;
    color: var(--text-muted);
    min-width: 48px;
    text-align: right;
    flex-shrink: 0;
  }

  .row-stale {
    font-size: 10px;
    padding: 1px 6px;
    border-radius: 4px;
    background: var(--bg-inset);
    color: var(--text-muted);
  }

  .row-remove {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    border: none;
    border-radius: 4px;
    background: transparent;
    color: var(--text-muted);
    cursor: pointer;
  }

  .row-remove:hover:not(:disabled) {
    background: var(--bg-surface-hover);
    color: var(--accent-red, #ef4444);
  }

  .fp-empty,
  .fp-empty-small {
    padding: 16px 12px;
    text-align: center;
    font-size: 12px;
    color: var(--text-muted);
  }

  .fp-add-section {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .fp-add-controls {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .fp-add-controls :global(.kit-text-input),
  .fp-add-controls :global(input) {
    flex: 1;
  }

  .fp-add-list {
    max-height: 160px;
    overflow-y: auto;
    border: 1px solid var(--border-muted);
    border-radius: var(--radius-sm, 6px);
  }

  .fp-add-row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 10px;
    font-size: 12px;
    cursor: pointer;
    border-bottom: 1px solid var(--border-muted);
  }

  .fp-add-row:last-child {
    border-bottom: none;
  }

  .fp-add-row:hover,
  .fp-add-row.checked {
    background: var(--bg-surface-hover);
  }
</style>
