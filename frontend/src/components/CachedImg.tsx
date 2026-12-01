import { Show, createEffect, createSignal, onCleanup, type JSX } from "solid-js";
import * as TabService from "../../bindings/olxnative/cmd/olx-native/tabservice";

/**
 * One favorites-row thumbnail served through the Go image store's disk
 * cache: the first open fetches it from the CDN, every later one is
 * served from <data>/images — no refetch when the list is reopened.
 * A failed load (or an absent URL) shows the fallback honestly.
 */

// Session-lifetime memo of finished loads (URL → data URL). Reopening
// the favorites tab must not re-encode or re-request anything the app
// already delivered this run.
const done = new Map<string, string>();

export default function CachedImg(props: {
  tabId: string;
  url: string;
  w: number;
  h: number;
  fallback: JSX.Element;
}) {
  const [src, setSrc] = createSignal(done.get(props.url) ?? "");
  createEffect(() => {
    const url = props.url;
    if (!url) return;
    const hit = done.get(url);
    if (hit) {
      setSrc(hit);
      return;
    }
    let alive = true;
    TabService.RequestThumbnail(props.tabId, url, props.w, props.h)
      .then((data) => {
        if (!alive || !data) return;
        done.set(url, data);
        setSrc(data);
      })
      .catch(() => {
        // The row keeps its honest fallback; the next open tries again.
      });
    onCleanup(() => {
      alive = false;
    });
  });
  return (
    <Show when={src()} fallback={props.fallback}>
      <img src={src()} alt="" />
    </Show>
  );
}
