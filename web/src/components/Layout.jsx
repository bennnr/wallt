import { Suspense, useEffect, useLayoutEffect, useState } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import {
  ArrowLeftRight,
  ArrowUp,
  BarChart3,
  CalendarDays,
  Inbox,
  LayoutDashboard,
  LogOut,
  Menu,
  Moon,
  Plus,
  ReceiptText,
  Settings2,
  Sun,
  Target,
  Users,
  WalletCards,
  WifiOff,
} from 'lucide-react'
import Logo from './Logo.jsx'
import Modal from './Modal.jsx'
import { Skeleton, SkeletonCard } from './Skeleton.jsx'
import { useAuth } from '../context/AuthContext.jsx'
import { THEME_LABELS, useTheme } from '../context/ThemeContext.jsx'
import { initials } from '../lib/visuals.jsx'
import { withWave } from '../lib/wave.js'
import { preloadPages } from '../routes.js'

const NAV = [
  { to: '/', label: 'Dashboard', icon: LayoutDashboard, group: 'Ringkasan', end: true },
  { to: '/resume', label: 'Resume', icon: BarChart3, group: 'Ringkasan' },
  { to: '/transactions', label: 'Transaksi', icon: ArrowLeftRight, group: 'Uang' },
  { to: '/calendar', label: 'Kalender', icon: CalendarDays, group: 'Uang' },
  { to: '/accounts', label: 'Akun', icon: WalletCards, group: 'Uang' },
  { to: '/budgets', label: 'Budget', icon: Target, group: 'Uang' },
  { to: '/bills', label: 'Tagihan', icon: ReceiptText, group: 'Uang' },
  { to: '/drafts', label: 'Draft', icon: Inbox, group: 'Otomasi' },
  { to: '/users', label: 'Pengguna', icon: Users, group: 'Sistem', ownerOnly: true },
  { to: '/settings', label: 'Pengaturan', icon: Settings2, group: 'Sistem' },
]

const GROUPS = ['Ringkasan', 'Uang', 'Otomasi', 'Sistem']

const BOTTOM = [
  { to: '/', label: 'Home', icon: LayoutDashboard, end: true },
  { to: '/transactions', label: 'Transaksi', icon: ArrowLeftRight },
  { to: '/calendar', label: 'Kalender', icon: CalendarDays },
]

const TITLES = {
  '/': 'Dashboard',
  '/resume': 'Resume bulanan',
  '/transactions': 'Transaksi',
  '/calendar': 'Kalender',
  '/accounts': 'Akun',
  '/budgets': 'Budget',
  '/bills': 'Tagihan',
  '/drafts': 'Draft review',
  '/users': 'Pengguna admin',
  '/settings': 'Pengaturan',
}

function useOnline() {
  const [online, setOnline] = useState(() => (typeof navigator === 'undefined' ? true : navigator.onLine))
  useEffect(() => {
    const up = () => setOnline(true)
    const down = () => setOnline(false)
    window.addEventListener('online', up)
    window.addEventListener('offline', down)
    return () => {
      window.removeEventListener('online', up)
      window.removeEventListener('offline', down)
    }
  }, [])
  return online
}

function isPlainClick(event) {
  return !event.defaultPrevented && event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey
}

function ThemePicker({ theme, themes, setTheme }) {
  return (
    <div className="theme-picker" role="group" aria-label="Tema">
      {themes.map((name) => (
        <button
          key={name}
          type="button"
          className={`theme-swatch t-${name}`}
          aria-pressed={theme === name}
          aria-label={`Tema ${THEME_LABELS[name]}`}
          title={THEME_LABELS[name]}
          onClick={() => setTheme(name)}
        />
      ))}
    </div>
  )
}

export default function Layout() {
  const { user, logout } = useAuth()
  const { theme, themes, setTheme, toggleTheme } = useTheme()
  const navigate = useNavigate()
  const location = useLocation()
  const online = useOnline()
  const [moreOpen, setMoreOpen] = useState(false)
  const [scrollY, setScrollY] = useState(0)

  const nav = NAV.filter((item) => !item.ownerOnly || user?.role === 'owner')

  useLayoutEffect(() => {
    window.scrollTo({ top: 0, behavior: 'instant' })
    setScrollY(0)
  }, [location.pathname])

  useEffect(() => {
    const onScroll = () => setScrollY(window.scrollY)
    onScroll()
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  useEffect(() => {
    const idle = window.requestIdleCallback || ((callback) => window.setTimeout(callback, 1200))
    const cancel = window.cancelIdleCallback || window.clearTimeout
    const handle = idle(() => preloadPages())
    return () => cancel(handle)
  }, [])

  const go = (to) => (event) => {
    if (!isPlainClick(event)) return
    event.preventDefault()
    setMoreOpen(false)
    if (to === location.pathname && !location.search) return
    withWave(() => navigate(to))
  }

  const quickAdd = () => {
    setMoreOpen(false)
    navigate('/transactions?add=1', { replace: location.pathname === '/transactions' })
  }

  const signOut = async () => {
    await logout()
    navigate('/login', { replace: true })
  }

  const title = TITLES[location.pathname] || 'wallt'
  const linkClass = (base) => ({ isActive }) => `${base}${isActive ? ' active' : ''}`

  return (
    <div className="app-shell">
      <a className="skip-link" href="#main-content">Lewati ke konten</a>

      <aside className="sidebar" aria-label="Navigasi utama">
        <div className="sidebar-brand">
          <Logo size={36} subtitle="keuangan pribadi" />
        </div>
        <button className="btn primary sidebar-add" type="button" onClick={quickAdd}>
          <Plus size={17} /> Catat transaksi
        </button>
        <nav className="side-nav">
          {GROUPS.map((group) => {
            const items = nav.filter((item) => item.group === group)
            if (!items.length) return null
            return (
              <div className="nav-group" key={group}>
                <span className="nav-group-label">{group}</span>
                {items.map((item) => (
                  <NavLink key={item.to} to={item.to} end={item.end} className={linkClass('nav-link')} onClick={go(item.to)}>
                    <item.icon size={18} aria-hidden="true" />
                    <span>{item.label}</span>
                  </NavLink>
                ))}
              </div>
            )
          })}
        </nav>
        <div className="sidebar-foot">
          <div className="sidebar-theme">
            <span className="more-section-label">Tema</span>
            <ThemePicker theme={theme} themes={themes} setTheme={setTheme} />
          </div>
          <div className="account-row">
            <span className="avatar" aria-hidden="true">{initials(user?.name || user?.email)}</span>
            <div className="account-row-copy">
              <strong>{user?.name || 'Pemilik'}</strong>
              <span>{user?.email || ''}</span>
            </div>
            <button className="icon-button" type="button" aria-label="Keluar" title="Keluar" onClick={signOut}>
              <LogOut size={17} />
            </button>
          </div>
        </div>
      </aside>

      <div className="app-main">
        <header className={`appbar${scrollY > 48 ? ' scrolled' : ''}`}>
          <Logo size={30} compact />
          <span className="appbar-title" aria-hidden={scrollY <= 48}>{title}</span>
          <div className="appbar-right">
            <button
              className="icon-button"
              type="button"
              onClick={toggleTheme}
              aria-label={`Ganti tema (sekarang ${THEME_LABELS[theme]})`}
            >
              {theme === 'frost' ? <Sun size={19} /> : <Moon size={19} />}
            </button>
          </div>
        </header>

        {!online ? (
          <span className="offline-pill" role="status">
            <WifiOff size={13} /> Offline: perubahan belum tersimpan
          </span>
        ) : null}

        <main className="page" id="main-content" tabIndex={-1}>
          <Suspense
            fallback={
              <div className="route-fallback" aria-label="Memuat halaman">
                <Skeleton width="36%" height={30} radius={8} />
                <Skeleton width="56%" height={12} />
                <div className="summary-grid">
                  {Array.from({ length: 4 }).map((_, index) => <SkeletonCard key={index} lines={2} />)}
                </div>
              </div>
            }
          >
            <Outlet />
          </Suspense>
        </main>
      </div>

      <button
        className={`scroll-top${scrollY > 640 ? ' visible' : ''}`}
        type="button"
        aria-label="Kembali ke atas"
        onClick={() => window.scrollTo({ top: 0, behavior: 'smooth' })}
      >
        <ArrowUp size={18} />
      </button>

      <nav className="bottom-nav" aria-label="Navigasi bawah">
        {BOTTOM.slice(0, 2).map((item) => (
          <NavLink key={item.to} to={item.to} end={item.end} className={linkClass('bottom-link')} onClick={go(item.to)}>
            <span className="bottom-icon"><item.icon size={20} /></span>
            <span>{item.label}</span>
          </NavLink>
        ))}
        <button className="bottom-fab" type="button" onClick={quickAdd} aria-label="Catat transaksi">
          <Plus size={26} />
        </button>
        {BOTTOM.slice(2).map((item) => (
          <NavLink key={item.to} to={item.to} className={linkClass('bottom-link')} onClick={go(item.to)}>
            <span className="bottom-icon"><item.icon size={20} /></span>
            <span>{item.label}</span>
          </NavLink>
        ))}
        <button
          className={`bottom-link${moreOpen ? ' active' : ''}`}
          type="button"
          onClick={() => setMoreOpen(true)}
          aria-haspopup="dialog"
          aria-expanded={moreOpen}
        >
          <span className="bottom-icon"><Menu size={20} /></span>
          <span>Lainnya</span>
        </button>
      </nav>

      <Modal open={moreOpen} onClose={() => setMoreOpen(false)} title="Menu" size="sm" variant="sheet">
        <nav className="more-grid" aria-label="Semua menu">
          {nav.map((item) => (
            <NavLink key={item.to} to={item.to} end={item.end} className={linkClass('more-tile')} onClick={go(item.to)}>
              <item.icon size={20} aria-hidden="true" />
              <span>{item.label}</span>
            </NavLink>
          ))}
        </nav>
        <div className="more-section">
          <span className="more-section-label">Tema {THEME_LABELS[theme]}</span>
          <ThemePicker theme={theme} themes={themes} setTheme={setTheme} />
        </div>
        <div className="more-section">
          <div className="account-row">
            <span className="avatar" aria-hidden="true">{initials(user?.name || user?.email)}</span>
            <div className="account-row-copy">
              <strong>{user?.name || 'Pemilik'}</strong>
              <span>{user?.email}</span>
            </div>
          </div>
          <button className="btn ghost sm" type="button" onClick={signOut}>
            <LogOut size={15} /> Keluar
          </button>
        </div>
      </Modal>
    </div>
  )
}
