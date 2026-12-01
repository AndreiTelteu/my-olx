import { createSignal } from "solid-js";
import * as TabService from "../bindings/olxnative/cmd/olx-native/tabservice";
import type { CategoryInfo } from "../bindings/olxnative/internal/olx/models/models";

// The OLX category tree as a process-wide store: the category picker is
// always visible, so the tree must exist even on a fresh tab, before
// any search page has delivered its own filters. The tree comes from
// TabService.Categories (one cached homepage fetch, Go side) and is
// hydrated from every page that arrives with its own copy of it.

export type CategoriesState = "idle" | "loading" | "ready" | "error";

const [categories, setCategories] = createSignal<CategoryInfo[]>([]);
const [catsState, setCatsState] = createSignal<CategoriesState>("idle");

let lastAttempt = 0;
const RETRY_AFTER = 60_000; // ms — one retry window after a failure

/** ensureCategories loads the tree once; a failure is retried lazily. */
export async function ensureCategories(): Promise<void> {
  if (catsState() === "ready") return;
  if (catsState() === "error" && Date.now() - lastAttempt < RETRY_AFTER) return;
  lastAttempt = Date.now();
  setCatsState("loading");
  try {
    const cats = await TabService.Categories();
    if (cats && cats.length > 0) {
      setCategories(cats);
      setCatsState("ready");
    } else {
      setCatsState("error");
    }
  } catch {
    // The homepage fetch failed (network, anti-bot wall): the picker
    // stays visible with an honest error, no fake tree.
    setCatsState("error");
  }
}

/** forceCategories retries the fetch now (the picker's retry button). */
export function forceCategories(): void {
  lastAttempt = 0;
  void ensureCategories();
}

/** seedCategories hydrates the tree from a page's own filters copy. */
export function seedCategories(cats: CategoryInfo[] | null | undefined): void {
  if (!cats || cats.length === 0) return;
  if (categories().length === 0) setCategories(cats);
}

export { categories, catsState };
