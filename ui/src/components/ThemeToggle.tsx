import { toggleTheme, useTheme } from '../theme'
import { MoonIcon, SunIcon } from './icons'
import { cx } from './ui'

export interface ThemeToggleProps {
  tone?: 'default' | 'sidebar'
  className?: string
}

// ThemeToggle appears on the login screen and in the sidebar. The sidebar is
// dark in both themes, so its tone uses sidebar-safe colours.
export function ThemeToggle({ tone = 'default', className }: ThemeToggleProps) {
  const dark = useTheme() === 'dark'
  const label = dark ? 'Switch to light theme' : 'Switch to dark theme'
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={toggleTheme}
      className={cx(
        'inline-flex h-7 w-7 items-center justify-center rounded-control transition-colors',
        tone === 'sidebar'
          ? 'text-slate-400 hover:bg-white/5 hover:text-white'
          : 'text-muted hover:bg-surface-muted hover:text-ink',
        className,
      )}
    >
      {dark ? <SunIcon className="h-4 w-4" /> : <MoonIcon className="h-4 w-4" />}
    </button>
  )
}

export default ThemeToggle
