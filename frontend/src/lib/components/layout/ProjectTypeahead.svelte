<script lang="ts">
  import { m } from "../../i18n/index.js";
  import type { DbProjectInfo as ProjectInfo } from "../../api/generated/index.js";
  import FavoriteProjectDropdown from "./FavoriteProjectDropdown.svelte";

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
    /** Dim label before the value on the closed trigger ("Project:"). */
    triggerPrefix?: string;
    /** Closed-trigger text for the all-projects choice; defaults to the
     * full "All Projects" label. Filter chips pass a short "All". */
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
</script>

<FavoriteProjectDropdown
  {projects}
  {value}
  {onselect}
  {onquery}
  {includeAll}
  {allowCustom}
  {customLabel}
  {placeholder}
  {title}
  {emptyLabel}
  {disabled}
  {triggerPrefix}
  {allLabel}
/>
