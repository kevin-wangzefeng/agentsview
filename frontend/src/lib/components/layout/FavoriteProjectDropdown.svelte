<script lang="ts">
  import { tick } from "svelte";
  import { formatCount } from "../../utils/format.js";
  import { m } from "../../i18n/index.js";
  import type { DbProjectInfo as ProjectInfo } from "../../api/generated/index.js";
  import { favoriteProjects } from "../../stores/favoriteProjects.svelte.js";
  import { sync } from "../../stores/sync.svelte.js";
  import { ui } from "../../stores/ui.svelte.js";
  import { fpText } from "../../utils/favoriteProjectsI18n.js";
  import {
    CheckIcon,
    ChevronDownIcon,
    SearchIcon,
    SettingsIcon,
    StarIcon,
  } from "../../icons.js";

  interface Props {
    projects: ProjectInfo[];
    value: string;
    onselect: (value: string) => void;
    onquery?: (query: string) => void;
    includeAll?: boolean;
    allowCustom?: boolean;
    customLabel?: string;
    placeholder?: string;
    title?: string;
    emptyLabel?: string;
    disabled?: boolean;
    triggerPrefix?: string;
    allLabel?: string;
  }

  let {
    projects,
    value,
    onselect,
    onquery = undefined,
    includeAll = true,
    allowCustom = false,
    customLabel = m.data_reclassify_use_custom_project({ query: "{query}" }),
    placeholder = m.shared_project_filter_placeholder(),
    title = m.shared_select_project(),
    emptyLabel = m.shared_no_matching_projects(),
    disabled = false,
    triggerPrefix = "",
    allLabel = m.shared_all_projects(),
  }: Props = $props();

  let open = $state(false);
  let query = $state("");
  let activeIndex = $state(0);
  let containerRef: HTMLDivElement | undefined = $state(undefined);
  let inputRef: HTMLInputElement | undefined = $state(undefined);

  const readOnly = $derived(sync.readOnly);

  interface OptionItem {
    name: string;
    label: string;
    count: number;
    isAll?: boolean;
    isAllFavorites?: boolean;
    isCustom?: boolean;
    isFavorite?: boolean;
    stale?: boolean;
  }

  const projectCountMap = $derived(
    new Map(projects.filter((p) => p.name !== "").map((p) => [p.name, p.session_count])),
  );

  const normalizedQuery = $derived(query.trim().toLowerCase());

  const favoriteOptions = $derived.by((): OptionItem[] => {
    const items: OptionItem[] = [];
    for (const fav of favoriteProjects.items) {
      if (!fav.name) continue;
      if (normalizedQuery && !fav.name.toLowerCase().includes(normalizedQuery)) {
        continue;
      }
      const count = projectCountMap.get(fav.name) ?? fav.session_count;
      items.push({
        name: fav.name,
        label: fav.name,
        count,
        isFavorite: true,
        stale: count === 0,
      });
    }
    return items;
  });

  const nonFavoriteOptions = $derived.by((): OptionItem[] => {
    const favSet = favoriteProjects.names;
    const items: OptionItem[] = [];
    for (const p of projects) {
      if (!p.name || favSet.has(p.name)) continue;
      if (normalizedQuery && !p.name.toLowerCase().includes(normalizedQuery)) {
        continue;
      }
      items.push({
        name: p.name,
        label: p.name,
        count: p.session_count,
        isFavorite: false,
      });
    }
    return items;
  });

  const showAllFavoritesOption = $derived(
    includeAll && !normalizedQuery && favoriteProjects.count > 0,
  );

  const flatOptions = $derived.by((): OptionItem[] => {
    const list: OptionItem[] = [];
    if (includeAll && !normalizedQuery) {
      list.push({
        name: "",
        label: m.shared_all_projects(),
        count: 0,
        isAll: true,
      });
      if (favoriteProjects.count > 0) {
        list.push({
          name: "__all_favorites__",
          label: fpText.allFavoriteProjects(),
          count: favoriteProjects.count,
          isAllFavorites: true,
        });
      }
    }
    list.push(...favoriteOptions, ...nonFavoriteOptions);
    const trimmed = query.trim();
    if (
      allowCustom &&
      trimmed &&
      !list.some((item) => item.name === trimmed)
    ) {
      list.push({
        name: trimmed,
        label: customLabel.replace("{query}", trimmed),
        count: 0,
        isCustom: true,
      });
    }
    return list;
  });

  const isAllFavoritesSelected = $derived(
    includeAll && value === "" && favoriteProjects.filterOnly,
  );

  const displayValue = $derived(
    value
      ? projects.find((p) => p.name === value)?.name ?? value
      : isAllFavoritesSelected
        ? fpText.allFavoriteProjects()
        : includeAll
          ? allLabel
          : placeholder,
  );

  const currentIsFavorite = $derived(
    isAllFavoritesSelected || (value !== "" && favoriteProjects.isFavorite(value)),
  );

  async function openMenu() {
    if (disabled) return;
    open = true;
    query = "";
    activeIndex = 0;
    onquery?.("");
    void favoriteProjects.load();
    await tick();
    inputRef?.focus();
  }

  function closeMenu() {
    open = false;
    query = "";
    onquery?.("");
  }

  function toggleMenu() {
    if (open) closeMenu();
    else void openMenu();
  }

  function selectItem(item: OptionItem) {
    if (item.isAllFavorites) {
      favoriteProjects.setFilterOnly(true);
      onselect("");
      closeMenu();
      return;
    }
    if (favoriteProjects.filterOnly) {
      favoriteProjects.setFilterOnly(false);
    }
    onselect(item.name);
    closeMenu();
  }

  function handleOptionMouseDown(event: MouseEvent, item: OptionItem) {
    event.preventDefault();
    selectItem(item);
  }

  function handleQueryInput(event: Event) {
    const target = event.currentTarget as HTMLInputElement;
    query = target.value;
    activeIndex = 0;
    onquery?.(query);
  }

  function handleKeydown(event: KeyboardEvent) {
    if (!open) {
      if (event.key === "ArrowDown" || event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        void openMenu();
      }
      return;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      closeMenu();
      return;
    }
    if (event.key === "ArrowDown") {
      event.preventDefault();
      if (flatOptions.length > 0) {
        activeIndex = (activeIndex + 1) % flatOptions.length;
      }
      return;
    }
    if (event.key === "ArrowUp") {
      event.preventDefault();
      if (flatOptions.length > 0) {
        activeIndex = (activeIndex - 1 + flatOptions.length) % flatOptions.length;
      }
      return;
    }
    if (event.key === "Enter") {
      event.preventDefault();
      const target = flatOptions[activeIndex];
      if (target) selectItem(target);
    }
  }

  async function handleToggleStar(event: MouseEvent, projectName: string) {
    event.preventDefault();
    event.stopPropagation();
    if (readOnly) return;
    try {
      await favoriteProjects.toggle(projectName);
    } catch {
      // store records error
    }
  }

  function openManager(event: MouseEvent) {
    event.preventDefault();
    event.stopPropagation();
    closeMenu();
    ui.activeModal = "favoriteProjects";
  }

  $effect(() => {
    if (!open) return;
    function onDocumentClick(event: MouseEvent) {
      if (containerRef && !containerRef.contains(event.target as Node)) {
        closeMenu();
      }
    }
    document.addEventListener("mousedown", onDocumentClick);
    return () => document.removeEventListener("mousedown", onDocumentClick);
  });

  function optionIndexOf(item: OptionItem): number {
    return flatOptions.indexOf(item);
  }
</script>

<div class="fav-typeahead" bind:this={containerRef}>
  <button
    type="button"
    class="fav-trigger"
    class:open
    {disabled}
    {title}
    aria-haspopup="listbox"
    aria-expanded={open}
    onclick={toggleMenu}
    onkeydown={handleKeydown}
  >
    {#if triggerPrefix}
      <span class="trigger-prefix">{triggerPrefix}</span>
    {/if}
    {#if currentIsFavorite}
      <StarIcon class="trigger-star" size="11" fill="currentColor" aria-hidden="true" />
    {/if}
    <span class="trigger-value kit-typeahead__value-label">{displayValue}</span>
    <ChevronDownIcon class="trigger-chevron" size="12" aria-hidden="true" />
  </button>

  {#if open}
    <div class="fav-popover">
      <div class="fav-search-row">
        <SearchIcon class="fav-search-icon" size="12" aria-hidden="true" />
        <input
          bind:this={inputRef}
          type="text"
          role="combobox"
          aria-expanded={open}
          aria-controls="fav-project-listbox"
          aria-autocomplete="list"
          class="fav-search-input"
          value={query}
          {placeholder}
          oninput={handleQueryInput}
          onkeydown={handleKeydown}
        />
      </div>

      <div id="fav-project-listbox" class="fav-list" role="listbox" aria-label={title}>
        {#if flatOptions.length === 0}
          <div class="fav-empty">{emptyLabel}</div>
        {:else}
          {#if includeAll && !normalizedQuery}
            {@const allItem = flatOptions[0]}
            {#if allItem?.isAll}
              {@const idx = 0}
              {@const allSelected = value === "" && !favoriteProjects.filterOnly}
              <div class="fav-option-row" class:active={activeIndex === idx}>
                <div
                  class="fav-option"
                  class:selected={allSelected}
                  role="option"
                  aria-selected={allSelected}
                  tabindex="-1"
                  onmouseenter={() => (activeIndex = idx)}
                  onmousedown={(e) => handleOptionMouseDown(e, allItem)}
                >
                  <span class="opt-check" aria-hidden="true">
                    {#if allSelected}<CheckIcon size="12" aria-hidden="true" />{/if}
                  </span>
                  <span class="opt-label kit-typeahead__option-label">{allItem.label}</span>
                </div>
              </div>
            {/if}
            {#if showAllFavoritesOption}
              {@const allFavItem = flatOptions[1]}
              {#if allFavItem?.isAllFavorites}
                {@const idx = 1}
                <div class="fav-option-row" class:active={activeIndex === idx}>
                  <div
                    class="fav-option"
                    class:selected={isAllFavoritesSelected}
                    role="option"
                    aria-selected={isAllFavoritesSelected}
                    tabindex="-1"
                    onmouseenter={() => (activeIndex = idx)}
                    onmousedown={(e) => handleOptionMouseDown(e, allFavItem)}
                  >
                    <span class="opt-check" aria-hidden="true">
                      {#if isAllFavoritesSelected}<CheckIcon size="12" aria-hidden="true" />{/if}
                    </span>
                    <StarIcon class="opt-all-fav-star" size="11" fill="currentColor" aria-hidden="true" />
                    <span class="opt-label kit-typeahead__option-label">{allFavItem.label}</span>
                    <span class="opt-meta kit-typeahead__option-meta">{formatCount(allFavItem.count)}</span>
                  </div>
                </div>
              {/if}
            {/if}
          {/if}

          {#if favoriteOptions.length > 0}
            <div class="fav-section-header">
              <StarIcon size="10" fill="currentColor" aria-hidden="true" />
              <span>{fpText.sectionFavorites()}</span>
            </div>
            {#each favoriteOptions as item (item.name)}
              {@const idx = optionIndexOf(item)}
              <div class="fav-option-row" class:active={activeIndex === idx}>
                <div
                  class="fav-option"
                  class:selected={value === item.name}
                  role="option"
                  aria-selected={value === item.name}
                  tabindex="-1"
                  onmouseenter={() => (activeIndex = idx)}
                  onmousedown={(e) => handleOptionMouseDown(e, item)}
                >
                  <span class="opt-check" aria-hidden="true">
                    {#if value === item.name}<CheckIcon size="12" aria-hidden="true" />{/if}
                  </span>
                  <span class="opt-label kit-typeahead__option-label" title={item.name}>{item.label}</span>
                  {#if item.stale}
                    <span class="opt-stale">{fpText.staleBadge()}</span>
                  {:else}
                    <span class="opt-meta kit-typeahead__option-meta">{formatCount(item.count)}</span>
                  {/if}
                </div>
                {#if !readOnly}
                  <button
                    type="button"
                    class="opt-star starred"
                    title={fpText.unstarProject(item.name)}
                    aria-label={fpText.unstarProject(item.name)}
                    onmousedown={(e) => handleToggleStar(e, item.name)}
                  >
                    <StarIcon size="12" fill="currentColor" aria-hidden="true" />
                  </button>
                {/if}
              </div>
            {/each}
          {/if}

          {#if nonFavoriteOptions.length > 0}
            {#if favoriteOptions.length > 0}
              <div class="fav-section-header">
                <span>{fpText.sectionAll()}</span>
              </div>
            {/if}
            {#each nonFavoriteOptions as item (item.name)}
              {@const idx = optionIndexOf(item)}
              <div class="fav-option-row" class:active={activeIndex === idx}>
                <div
                  class="fav-option"
                  class:selected={value === item.name}
                  role="option"
                  aria-selected={value === item.name}
                  tabindex="-1"
                  onmouseenter={() => (activeIndex = idx)}
                  onmousedown={(e) => handleOptionMouseDown(e, item)}
                >
                  <span class="opt-check" aria-hidden="true">
                    {#if value === item.name}<CheckIcon size="12" aria-hidden="true" />{/if}
                  </span>
                  <span class="opt-label kit-typeahead__option-label" title={item.name}>{item.label}</span>
                  <span class="opt-meta kit-typeahead__option-meta">{formatCount(item.count)}</span>
                </div>
                {#if !readOnly}
                  <button
                    type="button"
                    class="opt-star"
                    title={fpText.starProject(item.name)}
                    aria-label={fpText.starProject(item.name)}
                    onmousedown={(e) => handleToggleStar(e, item.name)}
                  >
                    <StarIcon size="12" aria-hidden="true" />
                  </button>
                {/if}
              </div>
            {/each}
          {/if}

          {#each flatOptions.filter((o) => o.isCustom) as item (item.name)}
            {@const idx = optionIndexOf(item)}
            <div class="fav-option-row" class:active={activeIndex === idx}>
              <div
                class="fav-option"
                role="option"
                aria-selected={false}
                tabindex="-1"
                onmouseenter={() => (activeIndex = idx)}
                onmousedown={(e) => handleOptionMouseDown(e, item)}
              >
                <span class="opt-check" aria-hidden="true"></span>
                <span class="opt-label kit-typeahead__option-label">{item.label}</span>
              </div>
            </div>
          {/each}
        {/if}
      </div>

      <div class="fav-footer">
        <button
          type="button"
          class="fav-manage-btn"
          onmousedown={openManager}
        >
          <SettingsIcon size="12" aria-hidden="true" />
          <span>{fpText.manageFavorites()}</span>
        </button>
      </div>
    </div>
  {/if}
</div>

<style>
  .fav-typeahead {
    position: relative;
    display: inline-flex;
    min-width: 0;
    max-width: 100%;
  }

  .fav-trigger {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 26px;
    max-width: 220px;
    min-width: 96px;
    padding: 0 8px;
    border-radius: var(--radius-sm, 6px);
    border: 1px solid var(--border-default);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 12px;
    cursor: pointer;
    white-space: nowrap;
  }

  .fav-trigger:hover:not(:disabled),
  .fav-trigger.open {
    border-color: var(--border-strong, var(--accent-blue));
    background: var(--bg-surface-hover);
  }

  .fav-trigger:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  .trigger-prefix {
    color: var(--text-muted);
    flex-shrink: 0;
  }

  .fav-trigger :global(.trigger-star) {
    color: var(--accent-amber, #f59e0b);
    flex-shrink: 0;
  }

  .trigger-value {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    flex: 1;
    text-align: left;
  }

  .fav-trigger :global(.trigger-chevron) {
    color: var(--text-muted);
    flex-shrink: 0;
  }

  .fav-popover {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    z-index: 60;
    width: 290px;
    max-width: 85vw;
    border-radius: var(--radius-md, 8px);
    border: 1px solid var(--border-default);
    background: var(--bg-surface);
    box-shadow: 0 10px 28px rgba(0, 0, 0, 0.22);
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  .fav-search-row {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 6px 8px;
    border-bottom: 1px solid var(--border-muted);
  }

  .fav-search-row :global(.fav-search-icon) {
    color: var(--text-muted);
    flex-shrink: 0;
  }

  .fav-search-input {
    width: 100%;
    border: none;
    outline: none;
    background: transparent;
    color: var(--text-primary);
    font-size: 12px;
  }

  .fav-list {
    max-height: 290px;
    overflow-y: auto;
    padding: 4px 0;
  }

  .fav-empty {
    padding: 12px;
    text-align: center;
    font-size: 12px;
    color: var(--text-muted);
  }

  .fav-section-header {
    display: flex;
    align-items: center;
    gap: 5px;
    padding: 5px 10px 3px;
    font-size: 10px;
    font-weight: 600;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .fav-section-header :global(svg) {
    color: var(--accent-amber, #f59e0b);
  }

  .fav-option-row {
    display: flex;
    align-items: center;
    padding-right: 4px;
  }

  .fav-option-row.active {
    background: var(--bg-surface-hover);
  }

  .fav-option {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 5px 6px 5px 8px;
    font-size: 12px;
    color: var(--text-primary);
    cursor: pointer;
  }

  .fav-option.selected .opt-label {
    font-weight: 600;
  }

  .opt-check {
    width: 14px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--accent-blue);
    flex-shrink: 0;
  }

  .fav-option :global(.opt-all-fav-star) {
    color: var(--accent-amber, #f59e0b);
    flex-shrink: 0;
  }

  .opt-label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .opt-meta {
    font-size: 11px;
    color: var(--text-muted);
    flex-shrink: 0;
  }

  .opt-stale {
    font-size: 10px;
    padding: 1px 5px;
    border-radius: 4px;
    background: var(--bg-inset);
    color: var(--text-muted);
    flex-shrink: 0;
  }

  .opt-star {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 20px;
    height: 20px;
    padding: 0;
    border: none;
    border-radius: 4px;
    background: transparent;
    color: var(--text-muted);
    opacity: 0.45;
    cursor: pointer;
    flex-shrink: 0;
  }

  .fav-option-row:hover .opt-star,
  .opt-star.starred {
    opacity: 1;
  }

  .opt-star.starred {
    color: var(--accent-amber, #f59e0b);
  }

  .opt-star:hover {
    background: var(--bg-inset);
    color: var(--accent-amber, #f59e0b);
  }

  .fav-footer {
    border-top: 1px solid var(--border-muted);
    padding: 4px;
  }

  .fav-manage-btn {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    padding: 5px 8px;
    border: none;
    border-radius: var(--radius-sm, 6px);
    background: transparent;
    color: var(--text-secondary);
    font-size: 12px;
    cursor: pointer;
    text-align: left;
  }

  .fav-manage-btn:hover {
    background: var(--bg-surface-hover);
    color: var(--text-primary);
  }
</style>
