import { createSignal } from "solid-js";
import type { TabSnapshot, PageState } from "../bindings/olxnative/internal/appcore/models";
import { seedCategories } from "./categories";

export const [tabs, setTabs] = createSignal<TabSnapshot[]>([]);
export const [activeTabId, setActiveTabId] = createSignal<string>("");
export const [pages, setPages] = createSignal<Record<string, PageState>>({});

export function upsertPage(p: PageState) {
  setPages((prev) => ({ ...prev, [p.tabId]: p }));
  // A page that carries its own copy of the category tree keeps the
  // always-visible picker stocked, even before its own first fetch.
  seedCategories(p.filters?.Categories);
}
