import { Show, createSignal, type JSX } from "solid-js";

/** An image that falls back to `fallback` when it cannot be loaded. */
export default function SafeImg(props: { src: string; fallback: JSX.Element; lazy?: boolean }) {
  const [bad, setBad] = createSignal(false);
  return (
    <Show when={props.src && !bad()} fallback={props.fallback}>
      <img src={props.src} alt="" loading={props.lazy ? "lazy" : undefined} onError={() => setBad(true)} />
    </Show>
  );
}
