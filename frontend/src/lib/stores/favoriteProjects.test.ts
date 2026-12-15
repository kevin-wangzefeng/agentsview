import { beforeEach, describe, expect, it, vi } from "vite-plus/test";
import * as api from "../api/favoriteProjects.js";
import { favoriteProjects } from "./favoriteProjects.svelte.js";

vi.mock("../api/favoriteProjects.js", () => ({
  listFavoriteProjects: vi.fn(),
  addFavoriteProject: vi.fn(),
  removeFavoriteProject: vi.fn(),
  bulkUpdateFavoriteProjects: vi.fn(),
  exportFavoriteProjects: vi.fn(),
  importFavoriteProjects: vi.fn(),
}));

describe("FavoriteProjectsStore", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    favoriteProjects.items = [];
    favoriteProjects.setFilterOnly(false);
    favoriteProjects.sortBy = "recent";
  });

  it("loads favorites and exposes names & staleNames", async () => {
    vi.mocked(api.listFavoriteProjects).mockResolvedValueOnce({
      projects: [
        { name: "alpha", created_at: "2026-12-01T00:00:00Z", session_count: 5, last_activity: "2026-12-10T00:00:00Z", stale: false },
        { name: "ghost", created_at: "2026-12-01T00:00:00Z", session_count: 0, stale: true },
      ],
    });

    await favoriteProjects.refresh();

    expect(favoriteProjects.count).toBe(2);
    expect(favoriteProjects.isFavorite("alpha")).toBe(true);
    expect(favoriteProjects.isFavorite("beta")).toBe(false);
    expect(favoriteProjects.staleNames).toEqual(["ghost"]);
  });

  it("toggles favorites optimistically and rolls back on failure", async () => {
    vi.mocked(api.addFavoriteProject).mockRejectedValueOnce(new Error("read-only"));

    await expect(favoriteProjects.add("alpha")).rejects.toThrow("read-only");
    expect(favoriteProjects.isFavorite("alpha")).toBe(false);
    expect(favoriteProjects.error).toContain("read-only");
  });

  it("persists sort preference and refreshes", async () => {
    vi.mocked(api.listFavoriteProjects).mockResolvedValueOnce({ projects: [] });

    await favoriteProjects.setSort("sessions");

    expect(favoriteProjects.sortBy).toBe("sessions");
    expect(localStorage.getItem("agentsview-favorite-projects-sort")).toBe("sessions");
    expect(api.listFavoriteProjects).toHaveBeenCalledWith(
      expect.objectContaining({ sort: "sessions" }),
    );
  });

  it("cleans up stale favorites via bulkUpdate", async () => {
    favoriteProjects.items = [
      { name: "active", created_at: "2026-12-01T00:00:00Z", session_count: 3, stale: false },
      { name: "stale-1", created_at: "2026-12-01T00:00:00Z", session_count: 0, stale: true },
    ];
    vi.mocked(api.bulkUpdateFavoriteProjects).mockResolvedValueOnce(undefined);
    vi.mocked(api.listFavoriteProjects).mockResolvedValueOnce({
      projects: [{ name: "active", created_at: "2026-12-01T00:00:00Z", session_count: 3, stale: false }],
    });

    const removed = await favoriteProjects.cleanupStale();

    expect(removed).toBe(1);
    expect(api.bulkUpdateFavoriteProjects).toHaveBeenCalledWith([], ["stale-1"]);
    expect(favoriteProjects.count).toBe(1);
  });
});
