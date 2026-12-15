<script lang="ts">
  import { Button, showFlash } from "@kenn-io/kit-ui";
  import { favoriteProjects } from "../../stores/favoriteProjects.svelte.js";
  import { sync } from "../../stores/sync.svelte.js";
  import { ui } from "../../stores/ui.svelte.js";
  import type { FavoriteProjectImportMode } from "../../api/favoriteProjects.js";
  import { fpText } from "../../utils/favoriteProjectsI18n.js";
  import { DownloadIcon, StarIcon, UploadIcon } from "../../icons.js";

  let fileInput: HTMLInputElement | undefined = $state(undefined);
  let pendingMode: FavoriteProjectImportMode = $state("merge");
  let busy = $state(false);

  const readOnly = $derived(sync.readOnly);

  async function handleExport() {
    if (busy) return;
    busy = true;
    try {
      const snap = await favoriteProjects.exportSnapshot();
      const blob = new Blob([JSON.stringify(snap, null, 2)], {
        type: "application/json",
      });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = "agentsview-favorite-projects.json";
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
      showFlash(fpText.exportSuccess(snap.projects.length), { tone: "success" });
    } catch (err) {
      showFlash(err instanceof Error ? err.message : String(err), { tone: "danger" });
    } finally {
      busy = false;
    }
  }

  function triggerImport(mode: FavoriteProjectImportMode) {
    if (readOnly || busy) return;
    pendingMode = mode;
    if (fileInput) {
      fileInput.value = "";
      fileInput.click();
    }
  }

  async function handleFileChange(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    busy = true;
    try {
      const raw = await file.text();
      const parsed: unknown = JSON.parse(raw);
      let projects: string[] | null = null;
      if (Array.isArray(parsed) && parsed.every((x) => typeof x === "string")) {
        projects = parsed;
      } else if (
        parsed &&
        typeof parsed === "object" &&
        "projects" in parsed &&
        Array.isArray((parsed as { projects: unknown }).projects) &&
        (parsed as { projects: unknown[] }).projects.every((x) => typeof x === "string")
      ) {
        projects = (parsed as { projects: string[] }).projects;
      }
      if (!projects) {
        showFlash(fpText.importInvalidFile(), { tone: "danger" });
        return;
      }
      const res = await favoriteProjects.importSnapshot(projects, pendingMode);
      showFlash(fpText.importSuccess(res.added, res.removed, res.skipped), {
        tone: "success",
      });
    } catch (err) {
      showFlash(err instanceof Error ? err.message : fpText.importInvalidFile(), {
        tone: "danger",
      });
    } finally {
      busy = false;
      input.value = "";
    }
  }
</script>

<div class="fp-settings">
  <p class="fp-settings-desc">{fpText.settingsDescription()}</p>
  <p class="fp-settings-count">
    {fpText.settingsCount(favoriteProjects.count, favoriteProjects.staleNames.length)}
  </p>

  <div class="fp-settings-actions">
    <Button
      size="sm"
      onclick={() => (ui.activeModal = "favoriteProjects")}
    >
      <StarIcon size="12" aria-hidden="true" />
      <span>{fpText.openManagerBtn()}</span>
    </Button>

    <Button
      size="sm"
      disabled={busy}
      onclick={handleExport}
    >
      <DownloadIcon size="12" aria-hidden="true" />
      <span>{fpText.exportBtn()}</span>
    </Button>

    {#if !readOnly}
      <Button
        size="sm"
        disabled={busy}
        onclick={() => triggerImport("merge")}
      >
        <UploadIcon size="12" aria-hidden="true" />
        <span>{fpText.importMergeBtn()}</span>
      </Button>

      <Button
        size="sm"
        disabled={busy}
        onclick={() => triggerImport("replace")}
      >
        <UploadIcon size="12" aria-hidden="true" />
        <span>{fpText.importReplaceBtn()}</span>
      </Button>
    {/if}
  </div>

  <input
    bind:this={fileInput}
    type="file"
    accept="application/json,.json"
    class="fp-hidden-file"
    onchange={handleFileChange}
  />
</div>

<style>
  .fp-settings {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .fp-settings-desc {
    margin: 0;
    font-size: 12px;
    color: var(--text-secondary);
    line-height: 1.5;
  }

  .fp-settings-count {
    margin: 0;
    font-size: 12px;
    color: var(--text-muted);
  }

  .fp-settings-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 4px;
  }

  .fp-hidden-file {
    display: none;
  }
</style>
