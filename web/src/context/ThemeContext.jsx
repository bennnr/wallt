import { createContext, useCallback, useContext, useLayoutEffect, useMemo, useState } from 'react'
import { withWave } from '../lib/wave.js'

const ThemeContext = createContext(null)
const STORAGE_KEY = 'wallt:theme'
const THEMES = ['emerald', 'frost', 'obsidian']
const THEME_COLOR = { emerald: '#0e201b', frost: '#eef2ef', obsidian: '#0e1626' }
export const THEME_LABELS = { emerald: 'Hutan', frost: 'Embun', obsidian: 'Malam' }

function initialTheme() {
  if (typeof window === 'undefined') return 'emerald'
  const stored = window.localStorage.getItem(STORAGE_KEY)
  if (THEMES.includes(stored)) return stored
  return 'emerald'
}

export function ThemeProvider({ children }) {
  const [theme, setThemeState] = useState(initialTheme)

  useLayoutEffect(() => {
    document.documentElement.dataset.theme = theme
    document.documentElement.style.colorScheme = theme === 'frost' ? 'light' : 'dark'
    try {
      window.localStorage.setItem(STORAGE_KEY, theme)
    } catch {
      /* storage may be disabled */
    }
    const meta = document.querySelector('meta[name="theme-color"]')
    if (meta) meta.setAttribute('content', THEME_COLOR[theme] || THEME_COLOR.emerald)
  }, [theme])

  const setTheme = useCallback((next) => {
    const target = THEMES.includes(next) ? next : 'emerald'
    if (target === document.documentElement.dataset.theme) return
    withWave(() => setThemeState(target))
  }, [])

  const toggleTheme = useCallback(() => {
    const current = THEMES.includes(document.documentElement.dataset.theme) ? document.documentElement.dataset.theme : 'emerald'
    withWave(() => setThemeState(THEMES[(THEMES.indexOf(current) + 1) % THEMES.length]))
  }, [])

  const value = useMemo(() => ({ theme, themes: THEMES, setTheme, toggleTheme }), [theme, setTheme, toggleTheme])
  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
}

export function useTheme() {
  const value = useContext(ThemeContext)
  if (!value) throw new Error('useTheme must be used inside ThemeProvider')
  return value
}
