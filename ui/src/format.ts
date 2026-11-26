const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

/** "1 secret" / "3 secrets" with an explicit plural form. */
export function plural(count: number, one: string, many: string): string {
  return `${count} ${count === 1 ? one : many}`
}

/** Two-letter avatar label, falling back to a dot for an empty name. */
export function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) {
    return '·'
  }
  return parts
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('')
}

/**
 * Compact relative label for `updated_at`. Returns an em dash for an empty or
 * invalid value, and "just now" for small clock skew.
 */
export function relativeTime(value: string, now: Date = new Date()): string {
  if (value === '') {
    return '—'
  }
  const then = new Date(value)
  const millis = then.getTime()
  if (Number.isNaN(millis)) {
    return '—'
  }
  const delta = now.getTime() - millis
  if (delta < MINUTE) {
    return 'just now'
  }
  if (delta < HOUR) {
    return `${Math.floor(delta / MINUTE)}m ago`
  }
  if (delta < DAY) {
    return `${Math.floor(delta / HOUR)}h ago`
  }
  if (delta < 2 * DAY) {
    return 'yesterday'
  }
  if (delta < 7 * DAY) {
    return `${Math.floor(delta / DAY)}d ago`
  }
  const label = `${MONTHS[then.getMonth()]} ${then.getDate()}`
  return then.getFullYear() === now.getFullYear() ? label : `${label}, ${then.getFullYear()}`
}
