import type { JSX } from "solid-js";

/**
 * Small inline icon set. One grid (20x20), one stroke (1.5px, round caps and
 * joins), currentColor. Drawn here so no glyph character stands in for an
 * icon and no icon font or dependency is needed.
 */
const paths = {
  back: () => <path d="M16 10H4.5M9.5 4.8 4.3 10l5.2 5.2" />,
  forward: () => <path d="M4 10h11.5M10.5 4.8l5.2 5.2-5.2 5.2" />,
  search: () => (
    <>
      <circle cx="8.8" cy="8.8" r="5.3" />
      <path d="m12.8 12.8 4 4" />
    </>
  ),
  heart: () => (
    <path d="M10 16.4S3.2 12.3 3.2 7.7A3.6 3.6 0 0 1 10 6.1a3.6 3.6 0 0 1 6.8 1.6c0 4.6-6.8 8.7-6.8 8.7Z" />
  ),
  plus: () => <path d="M10 4.5v11M4.5 10h11" />,
  chevronLeft: () => <path d="M12.3 4.6 6.9 10l5.4 5.4" />,
  chevronRight: () => <path d="M7.7 4.6 13.1 10l-5.4 5.4" />,
  chevronDown: () => <path d="m5 7.8 5 5 5-5" />,
  link: () => (
    <>
      <path d="M8.6 11.4a3 3 0 0 0 4.2 0l2.5-2.5a3 3 0 0 0-4.2-4.2l-.9.9" />
      <path d="M11.4 8.6a3 3 0 0 0-4.2 0l-2.5 2.5a3 3 0 0 0 4.2 4.2l.9-.9" />
    </>
  ),
  newTab: () => (
    <>
      <path d="M8.5 4H5.5A1.5 1.5 0 0 0 4 5.5v9A1.5 1.5 0 0 0 5.5 16h9a1.5 1.5 0 0 0 1.5-1.5v-3" />
      <path d="M11.5 3.8H16.2v4.7M16 4 9.5 10.5" />
    </>
  ),
  alert: () => (
    <>
      <path d="M10 3.6 17.4 16.4H2.6Z" />
      <path d="M10 8.4v3.6M10 14.3v.01" />
    </>
  ),
  shield: () => (
    <>
      <path d="M10 2.9 16 5.1v4.5c0 3.4-2.4 5.9-6 7.5-3.6-1.6-6-4.1-6-7.5V5.1Z" />
      <path d="M10 7.4v3.2M10 12.9v.01" />
    </>
  ),
  clock: () => (
    <>
      <circle cx="10" cy="10" r="6.8" />
      <path d="M10 6.2v4l2.7 1.6" />
    </>
  ),
  lock: () => (
    <>
      <rect x="4.8" y="9" width="10.4" height="7.2" rx="2" />
      <path d="M7.2 9V6.6a2.8 2.8 0 0 1 5.6 0V9" />
    </>
  ),
  user: () => (
    <>
      <circle cx="10" cy="7.2" r="3" />
      <path d="M4.2 16.4c.8-2.9 3.1-4.4 5.8-4.4s5 1.5 5.8 4.4" />
    </>
  ),
  globe: () => (
    <>
      <circle cx="10" cy="10" r="6.8" />
      <path d="M3.2 10h13.6M10 3.2c1.9 1.9 2.9 4.2 2.9 6.8s-1 4.9-2.9 6.8c-1.9-1.9-2.9-4.2-2.9-6.8s1-4.9 2.9-6.8Z" />
    </>
  ),
  image: () => (
    <>
      <rect x="3.4" y="4.4" width="13.2" height="11.2" rx="2.2" />
      <circle cx="7.6" cy="8.5" r="1.2" />
      <path d="m4 14 3.8-3.4 2.7 2.3 2-1.6 3.6 3" />
    </>
  ),
  info: () => (
    <>
      <circle cx="10" cy="10" r="6.8" />
      <path d="M10 9.3v4.2M10 6.6v.01" />
    </>
  ),
  check: () => <path d="m4.6 10.4 3.6 3.6 7.2-7.8" />,
  layers: () => (
    <>
      <path d="m10 3.4 7 3.8-7 3.8-7-3.8Z" />
      <path d="m3.2 12 6.8 3.8 6.8-3.8" />
    </>
  ),
  close: () => <path d="m5.2 5.2 9.6 9.6M14.8 5.2l-9.6 9.6" />,
  refresh: () => <path d="M16.2 10a6.2 6.2 0 1 1-1.9-4.4M16.3 3.8v3.6h-3.6" />,
  inbox: () => (
    <>
      <path d="m3.4 11.4 2-6.9h9.2l2 6.9v3.9a1 1 0 0 1-1 1H4.4a1 1 0 0 1-1-1Z" />
      <path d="M3.4 11.4h4.1l.8 1.9h3.4l.8-1.9h4.1" />
    </>
  ),
  logout: () => (
    <>
      <path d="M8 4H5.5A1.5 1.5 0 0 0 4 5.5v9A1.5 1.5 0 0 0 5.5 16H8" />
      <path d="m12.2 6.6 3.4 3.4-3.4 3.4M15.4 10H8" />
    </>
  ),
  star: () => (
    <path d="M10 2.8l2.3 4.6 5.1.6-3.8 3.4 1 5-4.6-2.6-4.6 2.6 1-5L2.6 8l5.1-.6Z" />
  ),
  trend: () => (
    <>
      <path d="M4.6 15.4 15.4 4.6" />
      <path d="M9.9 4.6h5.5v5.5" />
    </>
  ),
  sort: () => (
    <>
      <path d="M4.8 6h10.4M7 10h6.4M9.4 14h1.6" />
    </>
  ),
} satisfies Record<string, () => JSX.Element>;

export type IconName = keyof typeof paths;

interface IconProps {
  name: IconName;
  /** Rendered size in px; the drawing grid is always 20. */
  size?: 16 | 20 | 24;
  /** Solid fill (only meaningful for closed shapes such as the heart). */
  filled?: boolean;
  class?: string;
}

export default function Icon(props: IconProps) {
  const size = () => props.size ?? 16;
  return (
    <svg
      class={`icon ${props.class ?? ""}`}
      width={size()}
      height={size()}
      viewBox="0 0 20 20"
      fill={props.filled ? "currentColor" : "none"}
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      {paths[props.name]()}
    </svg>
  );
}
