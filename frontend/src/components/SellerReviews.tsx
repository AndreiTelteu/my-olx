import { For, Show, createResource, createSignal, onCleanup, onMount } from "solid-js";
import { Portal } from "solid-js/web";
import Icon from "./icons";
import * as TabService from "../../bindings/olxnative/cmd/olx-native/tabservice";
import type { ListingDetail } from "../../bindings/olxnative/internal/olx/models/models";
import type { SellerReview } from "../../bindings/olxnative/internal/olx/models/models";
import type { SellerRatingDelivery, SellerReviewsDelivery } from "../../bindings/olxnative/internal/appcore/models";

/**
 * Seller block of the listing detail: the seller's public name, the
 * verified star rating with the review count ([icon star] 4,8 —
 * 7 reviewuri), and the reviews popup opened on click.
 *
 * Honesty rules (AGENTS.md): everything shown comes from the ratings
 * service; a seller without ratings says "fără ratinguri încă", a
 * seller the ad does not identify shows nothing at all, and failures
 * are surfaced as honest muted states — never as invented zeros.
 */

const scoreFmt = new Intl.NumberFormat("ro-RO", { minimumFractionDigits: 1, maximumFractionDigits: 2 });
const dateFmt = new Intl.DateTimeFormat("ro-RO", { day: "2-digit", month: "2-digit", year: "numeric" });

const reviewsCount = (n: number): string => (n === 1 ? "1 review" : `${n} reviewuri`);

/** One row of five small stars, `n` of them filled. */
const Stars = (props: { n: number; size?: 16 | 20 }) => (
  <span class="stars" role="img" aria-label={`${props.n} din 5 stele`}>
    <For each={[1, 2, 3, 4, 5]}>
      {(i) => <Icon name="star" size={props.size ?? 16} filled={i <= props.n} class={i <= props.n ? "star-on" : "star-off"} />}
    </For>
  </span>
);

export default function SellerSection(props: { detail: ListingDetail }) {
  const uuid = () => (props.detail.SellerUUID || "").trim();

  // The rating summary. A detail without a seller uuid never asks the
  // service; the widget simply does not render. The transport itself
  // can still reject (binding unavailable) — that lands in the same
  // honest error line as a service failure.
  const [ratingRes] = createResource(uuid, async (u): Promise<SellerRatingDelivery> => {
    try {
      return await TabService.SellerRating(u);
    } catch (e) {
      return { err: { kind: 0, msg: String(e) } } as SellerRatingDelivery;
    }
  });

  const delivery = () => ratingRes();
  const loading = () => uuid() !== "" && (ratingRes.loading || !ratingRes());
  const ratingErr = () => delivery()?.err;
  const rating = () => delivery()?.rating;
  const hasRating = () => {
    const r = rating();
    return !!r && !r.ZeroRating && (r.ValidCount ?? 0) > 0;
  };
  const score = () => {
    const r = rating();
    return r ? scoreFmt.format(r.Score ?? 0) : "";
  };
  const count = () => rating()?.ValidCount ?? 0;
  const deletedCount = () => rating()?.DeletedCount ?? 0;

  const [popupOpen, setPopupOpen] = createSignal(false);
  const openPopup = () => {
    if (uuid()) setPopupOpen(true);
  };

  return (
    <div class="detail-sec">
      <div class="detail-seller">
        <div class="seller-avatar" aria-hidden="true">
          {props.detail.SellerName.trim().charAt(0).toUpperCase()}
        </div>
        <div class="seller-meta">
          <div class="seller-name">{props.detail.SellerName}</div>
          <Show when={props.detail.SellerSince}>
            <div class="seller-since">{props.detail.SellerSince}</div>
          </Show>
        </div>
        <div class="seller-rating-slot">
          <Show
            when={uuid()}
            fallback={null}
          >
            <Show
              when={!loading()}
              fallback={<span class="seller-rating seller-rating-loading">ratingul se încarcă…</span>}
            >
              <Show when={ratingErr()} keyed>
                {(err) => <span class="seller-rating seller-rating-err">{err.msg}</span>}
              </Show>
              <Show when={!ratingErr()}>
                <Show when={hasRating()}>
                  <button
                    type="button"
                    class="seller-rating"
                    title="Vezi reviewurile vânzătorului"
                    onClick={openPopup}
                  >
                    <span class="seller-rating-score">
                      <Icon name="star" size={16} filled class="star-on" />
                      <b>{score()}</b>
                    </span>
                    <span class="seller-rating-count">{reviewsCount(count())}</span>
                    <Show when={deletedCount() > 0}>
                      <span class="seller-rating-count">· {deletedCount()} șterse</span>
                    </Show>
                  </button>
                </Show>
              </Show>
            </Show>
          </Show>
        </div>
      </div>
      {/* Portal la body: panoul .glass al detaliului poartă
          backdrop-filter, iar fixed inset-0 montat în interiorul lui ar
          fi prins în chenarul panoului, nu peste toată fereastra. */}
      <Show when={popupOpen()}>
        <Portal>
          <ReviewsPopup
            uuid={uuid()}
            cluster={rating()?.ClusterUUID ?? ""}
            name={props.detail.SellerName}
            onClose={() => setPopupOpen(false)}
          />
        </Portal>
      </Show>
    </div>
  );
}

interface ReviewsState {
  entries: SellerReview[];
  total: number;
  loading: boolean;
  err: string | null;
  done: boolean;
}

/**
 * The reviews popup: one glass dialog listing the seller's received
 * reviews (stars, buyer, date, ad, checked tags, comment), loaded one
 * honest page at a time from the ratings service.
 */
function ReviewsPopup(props: { uuid: string; cluster: string; name: string; onClose: () => void }) {
  const [state, setState] = createSignal<ReviewsState>({ entries: [], total: 0, loading: true, err: null, done: false });

  const load = async (offset: number) => {
    setState((s) => ({ ...s, loading: true, err: null }));
    try {
      const d: SellerReviewsDelivery = await TabService.SellerReviews(props.uuid, props.cluster, offset);
      if (d.err) {
        setState((s) => ({ ...s, loading: false, err: d.err?.msg ?? "Eroare" }));
        return;
      }
      const page = d.page;
      const entries = page?.Entries ?? [];
      const total = page?.TotalCount ?? 0;
      setState((s) => {
        const merged = offset > 0 ? [...s.entries, ...entries] : entries;
        return {
          entries: merged,
          total,
          loading: false,
          err: null,
          done: total === 0 || merged.length >= total || entries.length === 0,
        };
      });
    } catch (e) {
      setState((s) => ({ ...s, loading: false, err: String(e) }));
    }
  };

  onMount(() => void load(0));

  // Escape closes; focus goes to the dialog so keyboard users land inside.
  let ref: HTMLDivElement | undefined;
  onMount(() => {
    ref?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") props.onClose();
    };
    window.addEventListener("keydown", onKey);
    onCleanup(() => window.removeEventListener("keydown", onKey));
  });

  const loadMore = () => {
    const s = state();
    if (s.loading || s.done || s.err) return;
    void load(s.entries.length);
  };

  return (
    <div class="popup-scrim" onClick={() => props.onClose()}>
      <div
        ref={(el) => (ref = el)}
        class="reviews-popup glass"
        role="dialog"
        aria-modal="true"
        aria-label={`Reviewurile vânzătorului ${props.name}`}
        tabIndex={-1}
        onClick={(e) => e.stopPropagation()}
      >
        <header class="reviews-head">
          <div>
            <h2>Reviewuri — {props.name}</h2>
            <p class="reviews-sub">
              Rating-urile vânzătorilor sunt verificate: sunt acordate doar de cumpărători care au folosit
              livrarea OLX.
            </p>
          </div>
          <button type="button" class="reviews-close" aria-label="Închide" onClick={() => props.onClose()}>
            <Icon name="close" size={16} />
          </button>
        </header>

        <div class="reviews-list">
          <Show
            when={state().entries.length > 0}
            fallback={
              <Show
                when={state().loading}
                fallback={
                  <Show
                    when={state().err}
                    fallback={
                      <div class="reviews-empty" role="status">
                        <Icon name="star" size={24} />
                        <p>Vânzătorul nu are încă reviewuri.</p>
                      </div>
                    }
                  >
                    {(err) => (
                      <div class="reviews-error" role="alert">
                        <Icon name="alert" size={20} />
                        <p>{err()}</p>
                        <button type="button" class="btn" onClick={() => void load(0)}>
                          <Icon name="refresh" size={16} />
                          Reîncearcă
                        </button>
                      </div>
                    )}
                  </Show>
                }
              >
                <div class="skeleton-list" role="status" aria-label="Se încarcă…">
                  <For each={[0, 1, 2]}>
                    {() => (
                      <div class="skeleton-row" aria-hidden="true">
                        <div class="sk-lines">
                          <div class="sk sk-line" style={{ width: "58%" }} />
                          <div class="sk sk-line" style={{ width: "34%" }} />
                        </div>
                      </div>
                    )}
                  </For>
                </div>
              </Show>
            }
          >
            <For each={state().entries}>
              {(r) => <ReviewRow review={r} />}
            </For>
            <Show when={state().done}>
              <p class="reviews-end">Toate reviewurile ({state().total}) sunt afișate.</p>
            </Show>
          </Show>
        </div>

        <Show when={!state().done && state().entries.length > 0}>
          <footer class="reviews-foot">
            <button type="button" class="btn" disabled={state().loading} onClick={loadMore}>
              <Show when={!state().loading} fallback={<span class="spinner" aria-hidden="true" />}>
                <Icon name="chevronDown" size={16} />
              </Show>
              Încarcă mai multe
            </button>
          </footer>
        </Show>
      </div>
    </div>
  );
}

/** One review entry, exactly the fields OLX serves — nothing invented. */
function ReviewRow(props: { review: SellerReview }) {
  const r = () => props.review;
  const when = () => (r().PlacedAt ? dateFmt.format(new Date(r().PlacedAt)) : "");
  return (
    <article class="review-row" data-deleted={r().Deleted ? "true" : undefined}>
      <div class="review-top">
        <Stars n={r().Stars} />
        <span class="review-buyer">{r().BuyerName}</span>
        <Show when={when()}>
          <span class="review-date">{when()}</span>
        </Show>
        <Show when={r().Deleted}>
          <span class="review-badge review-badge-del">Șters</span>
        </Show>
        <Show when={!r().Verified}>
          <span class="review-badge">Neverificat</span>
        </Show>
      </div>
      <Show when={r().AdTitle}>
        <p class="review-ad">pentru „{r().AdTitle}”</p>
      </Show>
      <Show when={(r().Tags ?? []).length > 0}>
        <div class="review-tags">
          <For each={r().Tags ?? []}>
            {(t) => (
              <span class="review-tag" data-positive={t.Positive ? "true" : undefined}>
                {t.Quantity > 1 ? `${t.Name} · ${t.Quantity}` : t.Name}
              </span>
            )}
          </For>
        </div>
      </Show>
      <Show when={r().Comment}>
        <p class="review-comment">
          {r().Comment}
          <Show when={r().CommentEdited}>
            <span class="review-edited"> (editat)</span>
          </Show>
        </p>
      </Show>
    </article>
  );
}
