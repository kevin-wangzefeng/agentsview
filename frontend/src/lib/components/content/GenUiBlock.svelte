<script lang="ts">
  import type { UiState, Value } from "../../vendor/paseo-genui-core/types.ts";
  import CodeBlock from "./CodeBlock.svelte";
  import GenUiNodeView from "./genui/GenUiNodeView.svelte";
  import { compileGenUi, evaluateGenUi } from "./genui/helpers.ts";

  interface Props {
    content: string;
    searchKey?: string;
  }

  let { content, searchKey }: Props = $props();

  let showSource = $state(false);
  let stateOverrides = $state<Record<string, Value>>({});

  let compiled = $derived(compileGenUi(content));

  // Reset local interactive overrides whenever the underlying spec changes.
  $effect(() => {
    void content;
    stateOverrides = {};
  });

  let effectiveState = $derived<UiState>({
    ...compiled.initial,
    ...stateOverrides,
  });

  let evaluated = $derived(
    compiled.program ? evaluateGenUi(compiled.program, effectiveState) : null,
  );

  let canRender = $derived(
    evaluated !== null && evaluated.roots.length > 0,
  );

  function handleStateChange(name: string, value: Value) {
    stateOverrides = { ...stateOverrides, [name]: value };
  }
</script>

{#if !canRender}
  <CodeBlock {content} language="ui" {searchKey} />
{:else}
  <div class="genui-block">
    <div class="genui-toolbar">
      <span class="genui-toolbar-label">Generative UI</span>
      <button
        type="button"
        class="genui-source-toggle"
        onclick={() => { showSource = !showSource; }}
      >
        {showSource ? "Rendered" : "Source"}
      </button>
    </div>

    {#if showSource}
      <CodeBlock {content} language="ui" {searchKey} />
    {:else if evaluated}
      <div class="genui-roots">
        {#each evaluated.roots as root (root.key)}
          <GenUiNodeView node={root} onStateChange={handleStateChange} />
        {/each}
      </div>
    {/if}
  </div>
{/if}

<style>
  .genui-block {
    margin: 6px 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .genui-toolbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .genui-toolbar-label {
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.02em;
    text-transform: uppercase;
    color: var(--text-muted);
  }
  /* kit-ui-check-ignore: compact inline GenUI toolbar toggle button */
  .genui-source-toggle {
    padding: 2px 8px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-muted);
    background: var(--bg-inset);
    color: var(--text-secondary);
    font-size: 11px;
    font-weight: 500;
    cursor: pointer;
  }
  .genui-source-toggle:hover {
    color: var(--text-primary);
    border-color: var(--border-default);
  }
  .genui-roots {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
</style>
