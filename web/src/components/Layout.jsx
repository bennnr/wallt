import { Suspense, useEffect, useState } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import {
  ArrowLeftRight,
  ArrowUp,
  BarChart3,
  CalendarDays,
  ChevronRight,
  Inbox,
  LayoutDashboard,
  Leaf,
  LogOut,
  Moon,
  Plus,
  ReceiptText,
  Settings2,
  Sun,
  Target,
  Users,
  WalletCards,
  WifiOff,
  Menu,
} from 'lucide-react'
import Logo from './Logo.jsx'
import Modal from './Modal.jsx'
import { Skeleton, SkeletonCard } from './Skeleton.jsx'
import { useAuth } from '../context/AuthContext.jsx'
import { useTheme } from '../context/ThemeContext.jsx'
import { initials } from '../lib/visuals.jsx'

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

export default function Layout() {
  const { user, logout } = useAuth()
  const { theme, toggleTheme } = useTheme()
  const navigate = useNavigate()
  const location = useLocation()
  const online = useOnline()
  const [moreOpen, setMoreOpen] = useState(false)
  const [showScrollTop, setShowScrollTop] = useState(false)

  useEffect(() => {
    window.scrollTo({ top: 0, behavior: 'instant' })
    setMoreOpen(false)
    setShowScrollTop(false)
  }, [location.pathname])

  useEffect(() => {
    const onScroll = () => setShowScrollTop(window.scrollY > 640)
    onScroll()
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  const quickAdd = () => navigate('/transactions?add=1', { replace: location.pathname === '/transactions' })

  return (
    <div className="app-shell">
      <div className="ambient" aria-hidden="true">
        <span className="blob blob-a" />
        <span className="blob blob-b" />
        <span className="blob blob-c" />
        <span className="noise" />
      </div>

      <aside className="sidebar glass" aria-label="Navigasi utama">
        <div className="sidebar-top">
          <Logo size={42} subtitle="personal finance" />
        </div>
        <button className="btn primary sidebar-add" type="button" onClick={quickAdd}>
          <Plus size={17} /> Catat transaksi
        </button>
        <nav className="side-nav">
          {GROUPS.map((group) => {
            const items = NAV.filter((item) => item.group === group && (!item.ownerOnly || user?.role === 'owner'))
            if (!items.length) return null
            return (
              <div className="nav-group" key={group}>
                <span className="nav-group-label">{group}</span>
                {items.map((item) => (
                  <NavLink
                    key={item.to}
                    to={item.to}
                    end={item.end}
                    className={({ isActive }) => `nav-link${isActive ? ' active' : ''}`}
                  >
                    <item.icon size={18} aria-hidden="true" />
                    <span>{item.label}</span>
                  </NavLink>
                ))}
              </div>
            )
          })}
        </nav>
        <div className="sidebar-foot">
          <button className="theme-switch" type="button" onClick={toggleTheme} aria-label="Ganti tema">
            {theme === 'emerald' ? <Leaf size={16} /> : theme === 'frost' ? <Moon size={16} /> : <Sun size={16} />}
            <span>Ganti tema</span>
          </button>
          <div className="user-card">
            <span className="avatar" aria-hidden="true">
              {initials(user?.name || user?.email)}
            </span>
            <div className="user-card-copy">
              <strong>{user?.name || 'Pemilik'}</strong>
              <span>{user?.email || ''}</span>
            </div>
            <button
              className="icon-button ghost"
              type="button"
              aria-label="Keluar"
              onClick={async () => {
                await logout()
                navigate('/login', { replace: true })
              }}
            >
              <LogOut size={16} />
            </button>
          </div>
        </div>
      </aside>

      <div className="app-main">
        <header className="topbar glass">
          <div className="topbar-left">
            <button
              className="icon-button ghost mobile-only"
              type="button"
              aria-label="Buka menu"
              onClick={() => setMoreOpen(true)}
            >
              <Menu size={20} />
            </button>
            <div className="topbar-brand mobile-only">
              <Logo size={30} compact />
            </div>
            <div className="topbar-title desktop-only">
              <span>{TITLES[location.pathname] || 'wallt'}</span>
            </div>
          </div>
          <div className="topbar-right">
            {!online ? (
              <span className="chip warning">
                <WifiOff size={13} /> Offline
              </span>
            ) : null}
            <button
              className="icon-button ghost desktop-only"
              type="button"
              onClick={toggleTheme}
              aria-label="Ganti tema"
              title="Ganti tema"
            >
              {theme === 'emerald' ? <Leaf size={18} /> : theme === 'frost' ? <Moon size={18} /> : <Sun size={18} />}
            </button>
            <button className="btn primary sm topbar-add" type="button" onClick={quickAdd}>
              <Plus size={16} />
              <span className="desktop-only">Catat</span>
            </button>
          </div>
        </header>

        <main className="page" id="main-content">
          <Suspense
            fallback={
              <div className="route-fallback" aria-label="Memuat halaman">
                <Skeleton width="36%" height={28} radius={8} />
                <Skeleton width="56%" height={12} />
                <div className="summary-grid">
                  {Array.from({ length: 6 }).map((_, index) => <SkeletonCard key={index} lines={2} />)}
                </div>
                <div className="glass card">
                  <Skeleton width="28%" height={14} />
                  <Skeleton width="100%" height={220} radius={16} style={{ marginTop: 16 }} />
                </div>
              </div>
            }
          >
            <Outlet />
          </Suspense>
        </main>
      </div>

      <button
        className={`scroll-top glass mobile-only${showScrollTop ? ' visible' : ''}`}
        type="button"
        aria-label="Kembali ke atas"
        onClick={() => window.scrollTo({ top: 0, behavior: 'smooth' })}
      >
        <ArrowUp size={18} />
      </button>

      <nav className="bottom-nav glass" aria-label="Navigasi bawah">
        <NavLink to="/" end className={({ isActive }) => `bottom-link${isActive ? ' active' : ''}`}>
          <LayoutDashboard size={20} />
          <span>Home</span>
        </NavLink>
        <NavLink
          to="/transactions"
          className={({ isActive }) => `bottom-link${isActive ? ' active' : ''}`}
        >
          <ArrowLeftRight size={20} />
          <span>Transaksi</span>
        </NavLink>
        <button className="bottom-fab" type="button" onClick={quickAdd} aria-label="Catat transaksi">
          <Plus size={24} />
        </button>
        <NavLink to="/calendar" className={({ isActive }) => `bottom-link${isActive ? ' active' : ''}`}>
          <CalendarDays size={20} />
          <span>Kalender</span>
        </NavLink>
        <button className="bottom-link" type="button" onClick={() => setMoreOpen(true)} aria-label="Menu lainnya">
          <Menu size={20} />
          <span>Lainnya</span>
        </button>
      </nav>

      <Modal open={moreOpen} onClose={() => setMoreOpen(false)} title="Menu" size="sm">
        <div className="more-menu">
          {NAV.filter((item) => !item.ownerOnly || user?.role === 'owner').map((item) => (
            <button
              key={item.to}
              className={`more-link${location.pathname === item.to ? ' active' : ''}`}
              type="button"
              onClick={() => {
                navigate(item.to)
                setMoreOpen(false)
              }}
            >
              <span className="more-icon">
                <item.icon size={18} />
              </span>
              <span>{item.label}</span>
              <ChevronRight size={16} className="more-chevron" />
            </button>
          ))}
        </div>
        <div className="more-user">
          <span className="avatar" aria-hidden="true">{initials(user?.name || user?.email)}</span>
          <div>
            <strong>{user?.name || 'Pemilik'}</strong>
            <span>{user?.email}</span>
          </div>
          <button
            className="btn ghost sm"
            type="button"
            onClick={async () => {
              await logout()
              navigate('/login', { replace: true })
            }}
          >
            <LogOut size={14} /> Keluar
          </button>
        </div>
      </Modal>
    </div>
  )
}
