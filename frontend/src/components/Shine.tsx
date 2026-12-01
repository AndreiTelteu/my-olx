/**
 * The rail's one-shot shine sweep, reused on other glass. Render it inside a
 * `position: relative` host; every time `n` changes to a new positive value
 * the sweep plays once (alternating class names restart the animation, the
 * same trick the tab pill uses). A freshly mounted instance with n > 0 plays
 * on mount, which is how menus use it.
 */
export default function Shine(props: { n: number }) {
  return (
    <span
      class="glass-shine"
      classList={{
        "run-a": props.n > 0 && props.n % 2 === 1,
        "run-b": props.n > 0 && props.n % 2 === 0,
      }}
      aria-hidden="true"
    />
  );
}
