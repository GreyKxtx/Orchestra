import { expect, it } from 'vitest'
import { total } from './price'
import { isHundred } from './hundred.helper'

it('adds up', () => {
  isHundred(total(2, 50))
})

it('adds nothing', () => {
  expect(total(0, 50)).toBe(0)
})
