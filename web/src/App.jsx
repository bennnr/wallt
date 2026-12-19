import { lazy } from 'react'
import { Navigate, Route, Routes, useLocation } from 'react-router-dom'
import Layout from './components/Layout.jsx'
import ErrorBoundary from './components/ErrorBoundary.jsx'
import Logo from './components/Logo.jsx'
import { useAuth } from './context/AuthContext.jsx'
import Login from './pages/Login.jsx'

const Dashboard = lazy(() => import('./pages/Dashboard.jsx'))
const Review = lazy(() => import('./pages/Review.jsx'))
const UsersPage = lazy(() => import('./pages/Users.jsx'))
const Transactions = lazy(() => import('./pages/Transactions.jsx'))
const CalendarPage = lazy(() => import('./pages/CalendarPage.jsx'))
const Accounts = lazy(() => import('./pages/Accounts.jsx'))
const Budgets = lazy(() => import('./pages/Budgets.jsx'))
const Bills = lazy(() => import('./pages/Bills.jsx'))
const Drafts = lazy(() => import('./pages/Drafts.jsx'))
const Settings = lazy(() => import('./pages/Settings.jsx'))

function Splash({ message = 'Menyiapkan wallt…' }) {
  return (
    <div className="fatal-screen">
      <div className="splash-card">
        <img src="/logo.svg" width="64" height="64" alt="" className="splash-logo" />
        <span className="splash-word">wallt</span>
        <span className="splash-message">{message}</span>
        <span className="splash-bar" aria-hidden="true" />
      </div>
    </div>
  )
}

function BootError({ message, onRetry }) {
  return (
    <div className="fatal-screen">
      <div className="glass fatal-card" role="alert">
        <Logo size={44} subtitle="personal finance" />
        <h1>Server tidak terjangkau</h1>
        <p>{message}</p>
        <button className="btn primary" type="button" onClick={onRetry}>Coba lagi</button>
      </div>
    </div>
  )
}

function ProtectedShell() {
  const { user, loading, bootError, refresh } = useAuth()
  const location = useLocation()

  if (loading) return <Splash />
  if (bootError) return <BootError message={bootError} onRetry={refresh} />
  if (!user) return <Navigate to="/login" replace state={{ from: location }} />
  return <Layout />
}

function LoginRoute() {
  const { user, loading } = useAuth()
  if (loading) return <Splash />
  if (user) return <Navigate to="/" replace />
  return <Login />
}

export default function App() {
  return (
    <ErrorBoundary>
      <Routes>
        <Route path="/login" element={<LoginRoute />} />
        <Route element={<ProtectedShell />}>
          <Route index element={<Dashboard />} />
          <Route path="resume" element={<Review />} />
          <Route path="transactions" element={<Transactions />} />
          <Route path="calendar" element={<CalendarPage />} />
          <Route path="accounts" element={<Accounts />} />
          <Route path="budgets" element={<Budgets />} />
          <Route path="bills" element={<Bills />} />
          <Route path="drafts" element={<Drafts />} />
          <Route path="users" element={<UsersPage />} />
          <Route path="settings" element={<Settings />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </ErrorBoundary>
  )
}
