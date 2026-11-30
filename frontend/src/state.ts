import { createSignal } from "solid-js";
import type { TabSnapshot, PageState } from "../bindings/olxnative/internal/appcore/models";

export const [tabs, setTabs] = createSignal<TabSnapshot[]>([]);
export const [activeTabId, setActiveTabId] = createSignal<string>("");
export const [pages, setPages] = createSignal<Record<string, PageState>>({});

export function upsertPage(p: PageState) {
  setPages((prev) => ({ ...prev, [p.tabId]: p }));
}
