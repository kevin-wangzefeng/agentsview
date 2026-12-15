// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { fireEvent, screen } from "@testing-library/svelte";
import { mount, unmount } from "svelte";
import type { DbProjectInfo as ProjectInfo } from "../../api/generated/index.js";
import { favoriteProjects } from "../../stores/favoriteProjects.svelte.js";
import FavoriteProjectDropdown from "./FavoriteProjectDropdown.svelte";

const projects: ProjectInfo[] = [
  { name: "agentsview", session_count: 3 },
  { name: "volcano", session_count: 4 },
  { name: "tmp-scratch", session_count: 1 },
];

describe("FavoriteProjectDropdown all-favorites filter option", () => {
  let component: Record<string, unknown> | null = null;

  beforeEach(() => {
    localStorage.clear();
    favoriteProjects.setFilterOnly(false);
    favoriteProjects.items = [
      {
        name: "agentsview",
        created_at: "2026-12-15T00:00:00Z",
        session_count: 3,
        last_activity: "2026-12-15T10:00:00Z",
        stale: false,
      },
      {
        name: "volcano",
        created_at: "2026-12-14T00:00:00Z",
        session_count: 4,
        last_activity: "2026-12-14T10:00:00Z",
        stale: false,
      },
    ];
  });

  afterEach(() => {
    if (component) {
      unmount(component);
      component = null;
    }
    favoriteProjects.items = [];
    favoriteProjects.setFilterOnly(false);
    document.body.innerHTML = "";
  });

  it("places All Favorite Projects right below All Projects and toggles filterOnly", async () => {
    const onselect = vi.fn();
    component = mount(FavoriteProjectDropdown, {
      target: document.body,
      props: { projects, value: "", onselect },
    });

    await fireEvent.click(screen.getByRole("button"));

    const options = screen.getAllByRole("option");
    expect(options[0]?.textContent?.trim()).toBe("All Projects");
    expect(options[1]?.textContent?.trim()).toMatch(/^All Favorite Projects\s+2$/);

    // Select "All Favorite Projects"
    await fireEvent.mouseDown(options[1]!);
    expect(onselect).toHaveBeenLastCalledWith("");
    expect(favoriteProjects.filterOnly).toBe(true);
    expect(screen.getByRole("button").textContent?.trim()).toBe("All Favorite Projects");

    // Re-open and verify All Favorite Projects is selected, then switch back to All Projects
    await fireEvent.click(screen.getByRole("button"));
    const reopened = screen.getAllByRole("option");
    expect(reopened[0]?.getAttribute("aria-selected")).toBe("false");
    expect(reopened[1]?.getAttribute("aria-selected")).toBe("true");

    await fireEvent.mouseDown(reopened[0]!);
    expect(favoriteProjects.filterOnly).toBe(false);
    expect(onselect).toHaveBeenLastCalledWith("");
  });

  it("clears filterOnly when selecting a specific project", async () => {
    favoriteProjects.setFilterOnly(true);
    const onselect = vi.fn();
    component = mount(FavoriteProjectDropdown, {
      target: document.body,
      props: { projects, value: "", onselect },
    });

    await fireEvent.click(screen.getByRole("button"));
    const scratchOption = screen.getByRole("option", { name: "tmp-scratch 1" });
    await fireEvent.mouseDown(scratchOption);

    expect(favoriteProjects.filterOnly).toBe(false);
    expect(onselect).toHaveBeenLastCalledWith("tmp-scratch");
  });
});
