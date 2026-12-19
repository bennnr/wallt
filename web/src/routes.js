import { lazy } from 'react'

const loaders = {
  Dashboard: () => import('./pages/Dashboard.jsx'),
  Review: () => import('./pages/Review.jsx'),
  Users: () => import('./pages/Users.jsx'),
  Transactions: () => import('./pages/Transactions.jsx'),
  CalendarPage: () => import('./pages/CalendarPage.jsx'),
  Accounts: () => import('./pages/Accounts.jsx'),
  Budgets: () => import('./pages/Budgets.jsx'),
  Bills: () => import('./pages/Bills.jsx'),
  Drafts: () => import('./pages/Drafts.jsx'),
  Settings: () => import('./pages/Settings.jsx'),
}

export const pages = Object.fromEntries(Object.entries(loaders).map(([name, load]) => [name, lazy(load)]))

export function preloadPages() {
  Object.values(loaders).forEach((load) => load().catch(() => {}))
}
