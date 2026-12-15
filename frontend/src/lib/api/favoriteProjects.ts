import { ApiError, getAuthToken, getGeneratedBase } from "./runtime.js";

export type FavoriteProjectSort = "recent" | "sessions";
export type FavoriteProjectImportMode = "merge" | "replace";

export interface FavoriteProjectItem {
  name: string;
  created_at: string;
  session_count: number;
  last_activity?: string;
  stale: boolean;
}

export interface FavoriteProjectsListResponse {
  projects: FavoriteProjectItem[];
}

export interface FavoriteProjectsSnapshot {
  version: number;
  exported_at: string;
  projects: string[];
}

export interface FavoriteProjectsImportResult {
  added: number;
  removed: number;
  skipped: number;
  total: number;
}

export interface ListFavoriteProjectsOptions {
  includeOneShot?: boolean;
  includeAutomated?: boolean;
  sort?: FavoriteProjectSort;
}

function buildUrl(path: string, query?: Record<string, string | boolean | undefined>): string {
  const base = getGeneratedBase();
  const params = new URLSearchParams();
  if (query) {
    for (const [k, v] of Object.entries(query)) {
      if (v === undefined) continue;
      params.set(k, String(v));
    }
  }
  const qs = params.toString();
  return `${base}${path}${qs ? `?${qs}` : ""}`;
}

async function requestJson<T>(
  path: string,
  init: RequestInit = {},
  query?: Record<string, string | boolean | undefined>,
): Promise<T> {
  const headers = new Headers(init.headers);
  const token = getAuthToken();
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  if (init.body !== undefined && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  const response = await fetch(buildUrl(path, query), {
    ...init,
    headers,
  });
  if (!response.ok) {
    let message = response.statusText || `HTTP ${response.status}`;
    try {
      const payload = (await response.json()) as { detail?: string; error?: string; title?: string };
      message = payload.detail || payload.error || payload.title || message;
    } catch {
      // Fall back to HTTP status text.
    }
    throw new ApiError(response.status, message);
  }
  if (response.status === 204) {
    return undefined as T;
  }
  return (await response.json()) as T;
}

export function listFavoriteProjects(
  options: ListFavoriteProjectsOptions = {},
): Promise<FavoriteProjectsListResponse> {
  return requestJson<FavoriteProjectsListResponse>(
    "/api/v1/favorite-projects",
    { method: "GET" },
    {
      include_one_shot: options.includeOneShot,
      include_automated: options.includeAutomated,
      sort: options.sort,
    },
  );
}

export function addFavoriteProject(projectName: string): Promise<void> {
  return requestJson<void>("/api/v1/favorite-projects", {
    method: "POST",
    body: JSON.stringify({ project_name: projectName }),
  });
}

export function removeFavoriteProject(projectName: string): Promise<void> {
  return requestJson<void>(
    "/api/v1/favorite-projects",
    { method: "DELETE" },
    { project_name: projectName },
  );
}

export function bulkUpdateFavoriteProjects(
  add: string[],
  remove: string[],
): Promise<void> {
  return requestJson<void>("/api/v1/favorite-projects/bulk", {
    method: "POST",
    body: JSON.stringify({ add, remove }),
  });
}

export function exportFavoriteProjects(): Promise<FavoriteProjectsSnapshot> {
  return requestJson<FavoriteProjectsSnapshot>(
    "/api/v1/favorite-projects/export",
    { method: "GET" },
  );
}

export function importFavoriteProjects(
  projects: string[],
  mode: FavoriteProjectImportMode,
): Promise<FavoriteProjectsImportResult> {
  return requestJson<FavoriteProjectsImportResult>(
    "/api/v1/favorite-projects/import",
    {
      method: "POST",
      body: JSON.stringify({ mode, projects }),
    },
  );
}
