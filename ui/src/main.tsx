import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'
import './index.css'
import { initTheme } from './theme'

initTheme()

const boot = document.getElementById('boot')
const root = document.getElementById('root')
if (!root) {
  throw new Error('root element is missing')
}

createRoot(root).render(
  <StrictMode>
    <App />
  </StrictMode>,
)

// Keep the static boot splash on screen briefly so it does not flash, then
// fade it out and remove it from the DOM.
if (boot !== null) {
  window.setTimeout(() => {
    boot.classList.add('boot-exit')
    window.setTimeout(() => boot.remove(), 220)
  }, 450)
}
