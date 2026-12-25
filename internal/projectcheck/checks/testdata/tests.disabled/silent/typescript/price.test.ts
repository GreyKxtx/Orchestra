import { describe, expect, it } from 'vitest'
import { pay } from './price'

const online = process.env.BANK_URL ? it : it.skip

describe('pay', () => {
  online('pays', async () => {
    expect(await pay(3)).toBe(true)
  })
  it.skipIf(process.platform === 'win32')('prints', () => {
    expect(pay(0)).toBeDefined()
  })
})

if (!process.env.SLOW) {
  it.skip('pays a thousand times', async () => {
    for (let i = 0; i < 1000; i++) expect(await pay(i)).toBe(true)
  })
}
