import {
  addFavoriteProject,
  bulkUpdateFavoriteProjects,
  exportFavoriteProjects,
  importFavoriteProjects,
  listFavoriteProjects,
  removeFavoriteProject,
  type FavoriteProjectImportMode,
  type FavoriteProjectItem,
  type FavoriteProjectSort,
  type FavoriteProjectsImportResult,
  type FavoriteProjectsSnapshot,
} from "../api/favoriteProjects.js";
import { failureMessage } from "../utils/failure.js";

const SORT_STORAGE_KEY = "agentsview-favorite-projects-sort";
const FILTER_STORAGE_KEY = "agentsview-favorite-projects-filter-only";

function loadStoredSort(): FavoriteProjectSort {
  try {
    const v = localStorage.getItem(SORT_STORAGE_KEY);
    if (v === "sessions" || v === "recent") return v;
  } catch {
    // ignore storage errors
  }
  return "recent";
}

function loadStoredFilterOnly(): boolean {
  try {
    return localStorage.getItem(FILTER_STORAGE_KEY) === "true";
  } catch {
    return false;
  }
}

class FavoriteProjectsStore {
  items: FavoriteProjectItem[] = $state([]);
  sortBy: FavoriteProjectSort = $state(loadStoredSort());
  filterOnly: boolean = $state(loadStoredFilterOnly());
  loading: boolean = $state(false);
  error: string | null = $state(null);

  private loaded = false;
  private lastVisibility = { includeOneShot: false, includeAutomated: false };
  private refreshSeq = 0;

  names = $derived(new Set(this.items.map((item) => item.name)));
  staleNames = $derived(
    this.items.filter((item) => item.stale).map((item) => item.name),
  );
  count = $derived(this.items.length);

  isFavorite(projectName: string | null | undefined): boolean {
    if (!projectName) return false;
    return this.names.has(projectName);
  }

  async load(options?: {
    includeOneShot?: boolean;
    includeAutomated?: boolean;
    force?: boolean;
  }): Promise<void> {
    if (options?.includeOneShot !== undefined) {
      this.lastVisibility.includeOneShot = options.includeOneShot;
    }
    if (options?.includeAutomated !== undefined) {
      this.lastVisibility.includeAutomated = options.includeAutomated;
    }
    if (this.loaded && !options?.force) return;
    await this.refresh();
  }

  async refresh(options?: {
    includeOneShot?: boolean;
    includeAutomated?: boolean;
  }): Promise<void> {
    if (options?.includeOneShot !== undefined) {
      this.lastVisibility.includeOneShot = options.includeOneShot;
    }
    if (options?.includeAutomated !== undefined) {
      this.lastVisibility.includeAutomated = options.includeAutomated;
    }
    const seq = ++this.refreshSeq;
    this.loading = true;
    this.error = null;
    try {
      const res = await listFavoriteProjects({
        includeOneShot: this.lastVisibility.includeOneShot,
        includeAutomated: this.lastVisibility.includeAutomated,
        sort: this.sortBy,
      });
      if (seq === this.refreshSeq) {
        this.items = res.projects ?? [];
        this.loaded = true;
      }
    } catch (err) {
      if (seq === this.refreshSeq) {
        this.error = failureMessage(err);
      }
    } finally {
      if (seq === this.refreshSeq) {
        this.loading = false;
      }
    }
  }

  async setSort(sort: FavoriteProjectSort): Promise<void> {
    if (this.sortBy === sort) return;
    this.sortBy = sort;
    try {
      localStorage.setItem(SORT_STORAGE_KEY, sort);
    } catch {
      // ignore
    }
    await this.refresh();
  }

  setFilterOnly(next: boolean): void {
    this.filterOnly = next;
    try {
      if (next) {
        localStorage.setItem(FILTER_STORAGE_KEY, "true");
      } else {
        localStorage.removeItem(FILTER_STORAGE_KEY);
      }
    } catch {
      // ignore
    }
  }

  toggleFilterOnly(): void {
    this.setFilterOnly(!this.filterOnly);
  }

  async toggle(projectName: string): Promise<boolean> {
    const name = projectName.trim();
    if (!name) return false;
    if (this.isFavorite(name)) {
      await this.remove(name);
      return false;
    }
    await this.add(name);
    return true;
  }

  async add(projectName: string): Promise<void> {
    const name = projectName.trim();
    if (!name) return;
    const prev = this.items;
    if (!this.isFavorite(name)) {
      this.items = [
        {
          name,
          created_at: new Date().toISOString(),
          session_count: 0,
          stale: false,
        },
        ...this.items,
      ];
    }
    this.error = null;
    try {
      await addFavoriteProject(name);
      await this.refresh();
    } catch (err) {
      this.items = prev;
      this.error = failureMessage(err);
      throw err;
    }
  }

  async remove(projectName: string): Promise<void> {
    const name = projectName.trim();
    if (!name) return;
    const prev = this.items;
    this.items = this.items.filter((item) => item.name !== name);
    this.error = null;
    try {
      await removeFavoriteProject(name);
      await this.refresh();
    } catch (err) {
      this.items = prev;
      this.error = failureMessage(err);
      throw err;
    }
  }

  async bulkUpdate(add: string[], remove: string[]): Promise<void> {
    if (add.length === 0 && remove.length === 0) return;
    this.error = null;
    try {
      await bulkUpdateFavoriteProjects(add, remove);
      await this.refresh();
    } catch (err) {
      this.error = failureMessage(err);
      throw err;
    }
  }

  async cleanupStale(): Promise<number> {
    const stale = this.staleNames;
    if (stale.length === 0) return 0;
    await this.bulkUpdate([], stale);
    return stale.length;
  }

  async exportSnapshot(): Promise<FavoriteProjectsSnapshot> {
    return exportFavoriteProjects();
  }

  async importSnapshot(
    projects: string[],
    mode: FavoriteProjectImportMode,
  ): Promise<FavoriteProjectsImportResult> {
    const res = await importFavoriteProjects(projects, mode);
    await this.refresh();
    return res;
  }
}

export const favoriteProjects = new FavoriteProjectsStore();
