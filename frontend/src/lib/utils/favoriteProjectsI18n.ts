import { getLocale } from "../i18n/index.js";

function isZh(): boolean {
  try {
    return getLocale().toLowerCase().startsWith("zh");
  } catch {
    return false;
  }
}

export const fpText = {
  allFavoriteProjects: () => (isZh() ? "所有收藏项目" : "All Favorite Projects"),
  sectionFavorites: () => (isZh() ? "已收藏项目" : "Favorite Projects"),
  sectionAll: () => (isZh() ? "全部项目" : "All Projects"),
  manageFavorites: () => (isZh() ? "管理收藏…" : "Manage favorites…"),
  starProject: (name: string) => (isZh() ? `收藏项目 ${name}` : `Favorite project ${name}`),
  unstarProject: (name: string) => (isZh() ? `取消收藏 ${name}` : `Unfavorite project ${name}`),
  filterOnlyFavorites: () => (isZh() ? "仅看收藏项目" : "Favorite projects only"),
  filterOnlyFavoritesShort: () => (isZh() ? "收藏项目" : "Favorite projects"),
  headerToggleFilterOn: () =>
    isZh() ? "关闭「仅看收藏项目」筛选" : "Show all projects (disable favorite projects filter)",
  headerToggleFilterOff: () =>
    isZh() ? "开启「仅看收藏项目」筛选" : "Filter sessions to favorite projects only",
  modalTitle: () => (isZh() ? "管理已收藏项目" : "Manage Favorite Projects"),
  modalSubtitle: () =>
    isZh()
      ? "收藏常用项目以便在筛选器与侧栏中快速定位。"
      : "Favorite frequently used projects to pin them in pickers and sidebar groups.",
  sortLabel: () => (isZh() ? "自动排序" : "Auto sort"),
  sortRecent: () => (isZh() ? "最近活跃优先" : "Most recent"),
  sortSessions: () => (isZh() ? "会话数优先" : "Most sessions"),
  staleBadge: () => (isZh() ? "暂无会话" : "No sessions"),
  cleanStale: (count: number) =>
    isZh() ? `清理 ${count} 个无效收藏` : `Clean ${count} stale`,
  addSearchPlaceholder: () =>
    isZh() ? "搜索并勾选要收藏的项目…" : "Search projects to add to favorites…",
  noFavoritesYet: () =>
    isZh()
      ? "还没有收藏的项目。在下方搜索或点击项目旁的星标即可添加。"
      : "No favorite projects yet. Search below or click the star next to any project.",
  noMatchingAdd: () =>
    isZh() ? "没有匹配的可添加项目" : "No matching projects to add",
  addSelected: (count: number) =>
    isZh() ? `添加选中 (${count})` : `Add selected (${count})`,
  close: () => (isZh() ? "关闭" : "Close"),
  remove: () => (isZh() ? "移除" : "Remove"),
  readOnlyHint: () =>
    isZh() ? "当前为只读模式，无法修改收藏列表。" : "Archive is read-only; favorites cannot be modified.",
  settingsTitle: () => (isZh() ? "项目收藏" : "Favorite Projects"),
  settingsDescription: () =>
    isZh()
      ? "导出或导入本机已收藏项目列表（JSON 格式），便于备份或迁移到其他环境。"
      : "Export or import your local favorite projects list as JSON for backup or migration.",
  settingsCount: (total: number, stale: number) =>
    isZh()
      ? `当前已收藏 ${total} 个项目${stale > 0 ? `（其中 ${stale} 个当前无可见会话）` : ""}`
      : `${total} favorite project${total === 1 ? "" : "s"}${stale > 0 ? ` (${stale} currently with 0 visible sessions)` : ""}`,
  exportBtn: () => (isZh() ? "导出 JSON" : "Export JSON"),
  importMergeBtn: () => (isZh() ? "导入（合并）" : "Import (Merge)"),
  importReplaceBtn: () => (isZh() ? "导入（覆盖）" : "Import (Replace)"),
  openManagerBtn: () => (isZh() ? "管理收藏列表" : "Manage Favorites"),
  importSuccess: (added: number, removed: number, skipped: number) =>
    isZh()
      ? `导入完成：新增 ${added}，移除 ${removed}，跳过 ${skipped}`
      : `Import complete: ${added} added, ${removed} removed, ${skipped} skipped`,
  importInvalidFile: () =>
    isZh()
      ? "JSON 格式无效：需要包含 projects 字符串数组。"
      : "Invalid JSON: expected an object with a projects string array (or a string array).",
  exportSuccess: (count: number) =>
    isZh() ? `已导出 ${count} 个收藏项目` : `Exported ${count} favorite project(s)`,
  tableFavoriteColumn: () => (isZh() ? "收藏" : "Fav"),
};
