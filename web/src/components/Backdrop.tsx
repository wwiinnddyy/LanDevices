export function Backdrop() {
  return (
    <svg
      aria-hidden="true"
      className="pointer-events-none fixed inset-0 -z-10 h-full w-full"
      viewBox="0 0 1440 900"
      preserveAspectRatio="xMidYMid slice"
    >
      <g className="text-sky-500/10 dark:text-sky-400/10">
        <polygon points="820,0 1440,0 1120,900 480,900" fill="currentColor" />
      </g>
      <g className="text-sky-600/6 dark:text-sky-300/6">
        <polygon points="1060,0 1440,0 1440,620 840,900" fill="currentColor" />
      </g>
      <line
        x1="820"
        y1="0"
        x2="480"
        y2="900"
        className="stroke-sky-600/20 dark:stroke-sky-400/20"
        strokeWidth="1.2"
      />
      <line
        x1="1120"
        y1="0"
        x2="840"
        y2="900"
        className="stroke-slate-400/15 dark:stroke-white/8"
        strokeWidth="1"
      />
    </svg>
  )
}
