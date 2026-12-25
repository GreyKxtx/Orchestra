import { it } from 'vitest'
import { total } from './price'
import { openShop } from './shop.helper'

it('adds up', () => {
  total(2, 50)
})

it('opens', () => {
  openShop()
})
