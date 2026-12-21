// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vite-plus/test";
import { flushSync, mount, unmount } from "svelte";
import GenUiBlock from "./GenUiBlock.svelte";

const WEEKLY_AUDIT_SPEC = `Card("每周精力审计与 Top 3 聚焦（2026-12-14 ~ 12-21）", [
  Row([
    Metric("有效人工投入", "31.2 h", "38 个会话（已三层去噪）", tone: "info"),
    Metric("工具/Side Project 占比", "76.4%", "23.8 h · 严重超配", tone: "bad"),
    Metric("7 天内硬截止", "18 项", "今日 2 项 · 明日 5 项", tone: "warn"),
    Metric("本周零投入主线", "2 条", "FIN / P0520（已豁免 LIFE）", tone: "bad")
  ]),
  Callout("本周精力出现明显偏科。", tone: "warn", title: "精力失衡告警"),
  SegmentedBar([
    {label: "工具环境与 Side Projects", value: 23.8, tone: "bad"},
    {label: "创业、原型与个人 IP", value: 5.3, tone: "info"},
    {label: "开源履职", value: 1.7, tone: "warn"},
    {label: "个人与财务", value: 0.4, tone: "neutral"}
  ], "h"),
  Tabs(["精力分布明细", "红线与沉寂雷达", "下周 Top 3 聚焦", "看板刷新与水位线"], [
    Stack([
      Table(
        ["宏观板块", "占比", "状态"],
        [
          ["工具环境与 Side Projects", "76.4%", Badge("严重超配", tone: "bad")],
          ["个人与财务", "1.1%", Badge("严重不足", tone: "bad")]
        ]
      ),
      Text("去噪附注", tone: "neutral")
    ]),
    Stack([
      Table(
        ["任务", "剩余"],
        [
          ["BRAND-1", Badge("今日", tone: "bad")]
        ]
      ),
      Callout("FIN / P0520 零投入", tone: "bad", title: "沉寂主线预警")
    ]),
    Steps([
      {title: "1. 今日清零两项红线", detail: "先发 Show Notes 邮件", status: "current"}
    ]),
    List([
      {title: "BRAND-1 补绑漏关联会话", detail: "attach 66d31794", icon: "link", value: "已完成", tone: "good"}
    ])
  ]),
  FollowUps([
    "帮我立即起草并核对 BRAND-1 邮件",
    "展开查看 7 天内全部到期任务清单"
  ])
])`;

describe("GenUiBlock", () => {
  const mounted: Array<{ instance: Record<string, unknown>; host: HTMLElement }> = [];

  function renderBlock(content: string) {
    const host = document.createElement("div");
    document.body.appendChild(host);
    const instance = mount(GenUiBlock, {
      target: host,
      props: { content },
    });
    flushSync();
    mounted.push({ instance, host });
    return host;
  }

  afterEach(() => {
    while (mounted.length > 0) {
      const entry = mounted.pop();
      if (!entry) break;
      unmount(entry.instance);
      entry.host.remove();
    }
  });

  it("renders native Card, Metrics, Callout, SegmentedBar, interactive Tabs, Steps, List and FollowUps", () => {
    const host = renderBlock(WEEKLY_AUDIT_SPEC);

    expect(host.querySelector(".genui-card-header")?.textContent).toContain(
      "每周精力审计与 Top 3 聚焦",
    );
    expect(host.querySelectorAll(".genui-metric")).toHaveLength(4);
    expect(host.querySelector(".genui-callout-title")?.textContent).toBe("精力失衡告警");
    expect(host.querySelectorAll(".genui-segmented-fill")).toHaveLength(4);
    expect(host.querySelectorAll(".genui-segmented-legend-item")).toHaveLength(4);

    // Tab 0 is active by default and renders Table with nested Badges
    const tabButtons = host.querySelectorAll<HTMLButtonElement>('[role="tab"]');
    expect(tabButtons).toHaveLength(4);
    expect(tabButtons[0]?.getAttribute("aria-selected")).toBe("true");
    expect(host.querySelector(".genui-tab-panel")?.textContent).toContain("严重超配");
    expect(host.querySelectorAll(".genui-tab-panel .genui-badge")).toHaveLength(2);

    // Switch to Tab 1 ("红线与沉寂雷达")
    tabButtons[1]?.click();
    flushSync();
    expect(tabButtons[1]?.getAttribute("aria-selected")).toBe("true");
    expect(host.querySelector(".genui-tab-panel")?.textContent).toContain("BRAND-1");
    expect(host.querySelector(".genui-tab-panel")?.textContent).toContain("沉寂主线预警");

    // Switch to Tab 2 ("下周 Top 3 聚焦") -> Steps
    tabButtons[2]?.click();
    flushSync();
    expect(host.querySelectorAll(".genui-step")).toHaveLength(1);
    expect(host.querySelector(".genui-step-title")?.textContent).toContain("今日清零两项红线");

    // Switch to Tab 3 ("看板刷新与水位线") -> List
    tabButtons[3]?.click();
    flushSync();
    expect(host.querySelectorAll(".genui-list-item")).toHaveLength(1);
    expect(host.querySelector(".genui-list-item")?.textContent).toContain("已完成");

    // FollowUps rendered as chips
    expect(host.querySelectorAll(".genui-followup-chip")).toHaveLength(2);
  });

  it("toggles between rendered view and raw source code", () => {
    const host = renderBlock(WEEKLY_AUDIT_SPEC);
    const toggle = host.querySelector<HTMLButtonElement>(".genui-source-toggle");
    expect(toggle?.textContent?.trim()).toBe("Source");
    expect(host.querySelector(".code-block")).toBeNull();

    toggle?.click();
    flushSync();
    expect(toggle?.textContent?.trim()).toBe("Rendered");
    expect(host.querySelector(".code-block")).not.toBeNull();
  });

  it("supports reactive local $state controls", () => {
    const spec = `$plan = "Basic"
price = $plan == "Pro" ? 29 : 12
Card("Estimate", [
  Choice($plan, ["Basic", "Pro"]),
  Metric("Price", "$" + String(price))
])`;
    const host = renderBlock(spec);
    expect(host.querySelector(".genui-metric-value")?.textContent).toBe("$12");

    const proBtn = Array.from(host.querySelectorAll<HTMLButtonElement>(".genui-choice-btn")).find(
      (btn) => btn.textContent?.trim() === "Pro",
    );
    proBtn?.click();
    flushSync();
    expect(host.querySelector(".genui-metric-value")?.textContent).toBe("$29");
  });

  it("falls back to markdown for niche components not natively implemented", () => {
    const spec = `Card("Effort", [
  Estimate([{title: "Theme tokens", low: 1, likely: 2, high: 4}], "d")
])`;
    const host = renderBlock(spec);
    expect(host.querySelector(".genui-fallback")?.textContent).toContain("Theme tokens");
  });

  it("falls back cleanly to CodeBlock when the ui spec has syntax errors", () => {
    const host = renderBlock("Card(unterminated [");
    expect(host.querySelector(".genui-block")).toBeNull();
    expect(host.querySelector(".code-block")).not.toBeNull();
  });
});
