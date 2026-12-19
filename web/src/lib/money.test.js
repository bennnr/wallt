import { describe, expect, it } from 'vitest'
import {
  digitsOnly,
  digitsToAmount,
  formatAxisMoney,
  formatRupiah,
  formatSignedRupiah,
  percentOf,
  toInteger,
} from './money.js'

describe('money formatting', () => {
  it('formats integer rupiah with dots and no decimals', () => {
    expect(formatRupiah(0)).toBe('Rp0')
    expect(formatRupiah(1234567)).toBe('Rp1.234.567')
    expect(formatRupiah(500)).toBe('Rp500')
    expect(formatRupiah('25000')).toBe('Rp25.000')
  })

  it('formats negative money with the sign before Rp', () => {
    expect(formatRupiah(-5000)).toBe('-Rp5.000')
  })

  it('rounds fractional input to integer rupiah', () => {
    expect(toInteger(1234.6)).toBe(1235)
    expect(toInteger(null)).toBe(0)
    expect(toInteger('not-a-number')).toBe(0)
  })

  it('sanitizes keypad digits', () => {
    expect(digitsOnly('Rp 1.234.567')).toBe('1234567')
    expect(digitsOnly(null)).toBe('')
    expect(digitsOnly('12a3')).toBe('123')
    expect(digitsOnly('12345678901234567')).toHaveLength(12)
    expect(digitsToAmount('25000')).toBe(25000)
    expect(digitsToAmount('')).toBe(0)
  })

  it('formats signed values for income and expense', () => {
    expect(formatSignedRupiah(25000, 'in')).toBe('+Rp25.000')
    expect(formatSignedRupiah(25000, 'out')).toBe('-Rp25.000')
  })

  it('uses compact labels for chart axes only', () => {
    expect(formatAxisMoney(1500000)).toBe('Rp2jt')
    expect(formatAxisMoney(125000)).toBe('Rp125rb')
    expect(formatAxisMoney(500)).toBe('Rp500')
  })

  it('calculates safe percentages', () => {
    expect(percentOf(25, 100)).toBe(25)
    expect(percentOf(10, 0)).toBe(0)
    expect(percentOf(300, 100)).toBe(300)
  })
})
