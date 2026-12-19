import { digitsOnly, digitsToAmount, toInteger } from './money.js'
import { todayISO } from './dates.js'

export function initialQuickAdd(overrides = {}) {
  return {
    type: 'expense',
    digits: '',
    date: todayISO(),
    categoryId: '',
    accountId: '',
    toAccountId: '',
    note: '',
    ...overrides,
  }
}

export function quickAddReducer(state, action) {
  switch (action.type) {
    case 'setType':
      return {
        ...state,
        type: action.value,
        categoryId: '',
        toAccountId: action.value === 'transfer' || action.value === 'saving' ? state.toAccountId : '',
      }
    case 'setDigits':
      return { ...state, digits: digitsOnly(action.value) }
    case 'appendDigit':
      return { ...state, digits: digitsOnly(`${state.digits}${action.value}`) }
    case 'backspace':
      return { ...state, digits: state.digits.slice(0, -1) }
    case 'clear':
      return { ...state, digits: '' }
    case 'preset': {
      const current = digitsToAmount(state.digits)
      return { ...state, digits: digitsOnly(String(current + toInteger(action.value))) }
    }
    case 'set':
      return { ...state, [action.field]: action.value }
    case 'reset':
      return initialQuickAdd(action.overrides)
    default:
      return state
  }
}

export function quickAddAmount(state) {
  return digitsToAmount(state.digits)
}

export function quickAddIsValid(state) {
  if (quickAddAmount(state) <= 0) return false
  if (!state.accountId) return false
  if (state.type === 'transfer') return Boolean(state.toAccountId) && String(state.toAccountId) !== String(state.accountId)
  if (state.type === 'saving') return Boolean(state.toAccountId)
  return Boolean(state.categoryId)
}
