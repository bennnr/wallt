import {
  Banknote,
  Briefcase,
  Building2,
  Car,
  CircleDollarSign,
  Cloud,
  CreditCard,
  Droplets,
  Dumbbell,
  Gamepad2,
  Gift,
  HeartHandshake,
  Home,
  Landmark,
  MoreHorizontal,
  PiggyBank,
  Plane,
  ReceiptText,
  ShoppingBag,
  ShoppingBasket,
  Smartphone,
  Sparkles,
  TrendingUp,
  Tv,
  Users,
  Utensils,
  Wallet,
  Wifi,
  Zap,
} from 'lucide-react'

export const CATEGORY_PALETTE = [
  '#7dd3fc', '#fca5a5', '#fcd34d', '#86efac', '#c4b5fd',
  '#f9a8d4', '#67e8f9', '#fbbf24', '#a3e635', '#93c5fd',
]

const ICON_NAMES = {
  utensils: Utensils,
  car: Car,
  home: Home,
  sparkles: Sparkles,
  basket: ShoppingBasket,
  gamepad: Gamepad2,
  shopping: ShoppingBag,
  users: Users,
  wallet: Wallet,
  briefcase: Briefcase,
  gift: Gift,
  trending: TrendingUp,
  plane: Plane,
  receipt: ReceiptText,
  zap: Zap,
  wifi: Wifi,
  droplets: Droplets,
  dumbbell: Dumbbell,
  cloud: Cloud,
  tv: Tv,
  heart: HeartHandshake,
  bank: Landmark,
  phone: Smartphone,
  cash: Banknote,
  piggy: PiggyBank,
  card: CreditCard,
  building: Building2,
  more: MoreHorizontal,
  dollar: CircleDollarSign,
}

function hashIndex(text, length) {
  let hash = 0
  for (let i = 0; i < text.length; i += 1) hash = (hash * 31 + text.charCodeAt(i)) % 9973
  return hash % length
}

export function categoryIcon(category) {
  if (category?.icon && ICON_NAMES[category.icon]) return ICON_NAMES[category.icon]
  const name = `${category?.name || ''} ${category?.group || ''}`.toLowerCase()
  if (/food|makan|jajan|grocer|buah|masak/.test(name)) return Utensils
  if (/transport|bensin|parkir|gojek|ojek/.test(name)) return Car
  if (/home|rumah|ipl|laundry|perabot/.test(name)) return Home
  if (/skin|body|sabun|shampo/.test(name)) return Sparkles
  if (/shop|belanja|fashion/.test(name)) return ShoppingBag
  if (/entertain|game|hiburan|netflix|tv|icloud/.test(name)) return Gamepad2
  if (/family|keluarga|ortu|anak/.test(name)) return Users
  if (/gaji|salary|income|bonus|lembur|sppd/.test(name)) return Briefcase
  if (/saving|tabung|invest/.test(name)) return PiggyBank
  if (/bill|tagihan|pln|pdam|wifi|gym|member/.test(name)) return ReceiptText
  if (/gift|hadiah/.test(name)) return Gift
  return CircleDollarSign
}

export function categoryColor(category) {
  if (category?.color) return category.color
  const key = String(category?.name || category?.category_id || category?.id || 'x')
  return CATEGORY_PALETTE[hashIndex(key, CATEGORY_PALETTE.length)]
}

export const ACCOUNT_TYPES = {
  bank: { label: 'Bank', icon: Landmark },
  ewallet: { label: 'E-wallet', icon: Smartphone },
  cash: { label: 'Tunai', icon: Banknote },
  savings: { label: 'Tabungan', icon: PiggyBank },
  credit: { label: 'Kartu kredit', icon: CreditCard },
}

export function accountMeta(account) {
  return ACCOUNT_TYPES[account?.type] || { label: account?.type || 'Akun', icon: Wallet }
}

export const TX_TYPES = {
  expense: { label: 'Pengeluaran', tone: 'expense' },
  income: { label: 'Pemasukan', tone: 'income' },
  transfer: { label: 'Transfer', tone: 'transfer' },
  saving: { label: 'Tabungan', tone: 'saving' },
  bill: { label: 'Tagihan', tone: 'bill' },
}

export const BILL_STATUS = {
  paid: { label: 'Lunas', tone: 'positive' },
  due: { label: 'Jatuh tempo', tone: 'warning' },
  overdue: { label: 'Terlambat', tone: 'negative' },
  unpaid: { label: 'Belum bayar', tone: 'neutral' },
}

export function initials(name) {
  const clean = String(name || 'W').trim()
  return clean
    .split(/\s+/)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase())
    .join('')
}
