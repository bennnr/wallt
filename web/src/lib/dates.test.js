import { describe, expect, it } from 'vitest'
import {
  calendarGrid,
  dueDateForMonth,
  groupByDate,
  monthEndISO,
  monthLabel,
  monthStartISO,
  shiftMonth,
} from './dates.js'

describe('date helpers', () => {
  it('labels months in Indonesian and shifts across year boundaries', () => {
    expect(monthLabel('2026-11')).toBe('November 2026')
    expect(monthLabel('2026-11', { long: false })).toBe('Nov 2026')
    expect(shiftMonth('2026-01', -1)).toBe('2025-12')
    expect(shiftMonth('2026-12', 1)).toBe('2027-01')
  })

  it('returns inclusive month ranges', () => {
    expect(monthStartISO('2026-11')).toBe('2026-11-01')
    expect(monthEndISO('2026-11')).toBe('2026-11-30')
    expect(monthEndISO('2026-02')).toBe('2026-02-28')
    expect(monthEndISO('2024-02')).toBe('2024-02-29')
  })

  it('builds a Monday-first calendar grid', () => {
    const grid = calendarGrid('2026-11')
    expect(grid.length % 7).toBe(0)
    expect(grid.length).toBeGreaterThanOrEqual(35)
    expect(grid[0].date.getDay()).toBe(1)
    expect(grid.some((cell) => cell.key === '2026-11-01')).toBe(true)
  })

  it('clamps due days to the last day of the month', () => {
    expect(dueDateForMonth('2026-02', 31)).toBe('2026-02-28')
    expect(dueDateForMonth('2026-11', 1)).toBe('2026-11-01')
    expect(dueDateForMonth('2026-11', 0)).toBe('2026-11-01')
  })

  it('groups transactions by date descending', () => {
    const grouped = groupByDate([
      { id: 1, date: '2026-11-01' },
      { id: 2, date: '2026-11-03' },
      { id: 3, date: '2026-11-03' },
    ])
    expect(grouped.map((group) => group.date)).toEqual(['2026-11-03', '2026-11-01'])
    expect(grouped[0].items).toHaveLength(2)
  })
})
