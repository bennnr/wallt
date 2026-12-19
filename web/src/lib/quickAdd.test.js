import { describe, expect, it } from 'vitest'
import { initialQuickAdd, quickAddAmount, quickAddIsValid, quickAddReducer } from './quickAdd.js'

const base = {
  type: 'expense',
  digits: '',
  date: '2026-11-02',
  categoryId: '4',
  accountId: '1',
  toAccountId: '',
  note: '',
}

describe('quick add reducer', () => {
  it('appends digits, handles 000, and removes the last digit', () => {
    let state = initialQuickAdd(base)
    state = quickAddReducer(state, { type: 'appendDigit', value: '2' })
    state = quickAddReducer(state, { type: 'appendDigit', value: '5' })
    state = quickAddReducer(state, { type: 'appendDigit', value: '000' })
    expect(state.digits).toBe('25000')
    expect(quickAddAmount(state)).toBe(25000)
    state = quickAddReducer(state, { type: 'backspace' })
    expect(state.digits).toBe('2500')
  })

  it('adds presets to the current amount', () => {
    let state = initialQuickAdd({ ...base, digits: '5000' })
    state = quickAddReducer(state, { type: 'preset', value: 20000 })
    expect(state.digits).toBe('25000')
  })

  it('clears the category when switching type', () => {
    let state = initialQuickAdd(base)
    state = quickAddReducer(state, { type: 'setType', value: 'income' })
    expect(state.type).toBe('income')
    expect(state.categoryId).toBe('')
  })

  it('validates required fields per type', () => {
    expect(quickAddIsValid(initialQuickAdd(base))).toBe(false)
    expect(quickAddIsValid(initialQuickAdd({ ...base, digits: '25000' }))).toBe(true)
    expect(quickAddIsValid(initialQuickAdd({ ...base, digits: '25000', categoryId: '' }))).toBe(false)
    expect(
      quickAddIsValid(initialQuickAdd({ ...base, type: 'transfer', digits: '25000', categoryId: '', toAccountId: '2' })),
    ).toBe(true)
    expect(
      quickAddIsValid(initialQuickAdd({ ...base, type: 'transfer', digits: '25000', categoryId: '', toAccountId: '1' })),
    ).toBe(false)
    expect(
      quickAddIsValid(initialQuickAdd({ ...base, type: 'saving', digits: '25000', categoryId: '', toAccountId: '2' })),
    ).toBe(true)
  })
})
