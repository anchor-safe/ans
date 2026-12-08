import { useId } from 'react'

export interface HarborProps {
  className?: string
  label?: string
}

// HarborMark is the single-colour mark for dark surfaces such as the sidebar.
// The keyhole is masked out so the surface shows through.
export function HarborMark({ className, label }: HarborProps) {
  const maskId = `harbor-mark-${useId().replace(/[^a-zA-Z0-9_-]/g, '')}`
  return (
    <svg
      viewBox="0 0 512 512"
      className={className}
      role={label === undefined ? undefined : 'img'}
      aria-label={label}
      aria-hidden={label === undefined ? true : undefined}
      focusable="false"
    >
      {label !== undefined && <title>{label}</title>}
      <defs>
        <mask id={maskId}>
          <rect width="512" height="512" fill="white" />
          <circle cx="256" cy="118" r="19" fill="black" />
          <path d="M247 132h18l7 38h-32z" fill="black" />
        </mask>
      </defs>
      <g fill="currentColor" mask={`url(#${maskId})`}>
        <circle cx="256" cy="126" r="64" />
        <rect x="238" y="186" width="36" height="150" rx="18" />
        <rect x="186" y="212" width="140" height="26" rx="13" />
        <path d="M256 338c-58 0-100-26-120-70 34 6 62 26 78 56l18 32z" />
        <path d="M256 338c58 0 100-26 120-70-34 6-62 26-78 56l-18 32z" />
        <path d="M136 268 126 224l40 26z" />
        <path d="M376 268 386 224l-40 26z" />
      </g>
      <g stroke="currentColor" strokeWidth="12" strokeLinecap="round" opacity="0.7">
        <path d="M256 48v18" />
        <path d="M196 62l9 15" />
        <path d="M316 62l-9 15" />
      </g>
    </svg>
  )
}

// HarborBadge is the app-icon execution for light surfaces and the favicon.
export function HarborBadge({ className, label = 'Anchor Safe' }: HarborProps) {
  const maskId = `harbor-badge-${useId().replace(/[^a-zA-Z0-9_-]/g, '')}`
  return (
    <svg viewBox="0 0 512 512" className={className} role="img" aria-label={label} focusable="false">
      <title>{label}</title>
      <rect width="512" height="512" rx="116" fill="#0B1424" />
      <defs>
        <mask id={maskId}>
          <rect width="512" height="512" fill="white" />
          <circle cx="256" cy="118" r="19" fill="black" />
          <path d="M247 132h18l7 38h-32z" fill="black" />
        </mask>
      </defs>
      <g fill="#2DD4BF" mask={`url(#${maskId})`}>
        <circle cx="256" cy="126" r="64" />
        <rect x="238" y="186" width="36" height="150" rx="18" />
        <rect x="186" y="212" width="140" height="26" rx="13" />
        <path d="M256 338c-58 0-100-26-120-70 34 6 62 26 78 56l18 32z" />
        <path d="M256 338c58 0 100-26 120-70-34 6-62 26-78 56l-18 32z" />
        <path d="M136 268 126 224l40 26z" />
        <path d="M376 268 386 224l-40 26z" />
      </g>
      <g stroke="#0F766E" strokeWidth="12" strokeLinecap="round">
        <path d="M256 48v18" />
        <path d="M196 62l9 15" />
        <path d="M316 62l-9 15" />
      </g>
    </svg>
  )
}
