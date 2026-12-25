import { describe, expect, it } from 'vitest'
import { discount, total } from './price'

describe('total', () => {
  it.only('of two', () => {
    expect(total(2, 50)).toBe(100)
  })
  it('of none', () => {
    expect(total(0, 50)).toBe(0)
  })
})

describe.skip('discount', () => {
  it('of nothing', () => {
    expect(discount(0)).toBe(0)
  })
})
