import { test } from 'node:test'
import assert from 'node:assert/strict'
import { follow, hold, settle, spread } from '../src/liveorder.ts'

const by = (s: Record<number, number>) => (id: number) => s[id] || 0

test('neighbours that are nearly level keep their places', () => {
  assert.deepEqual(settle([1, 2, 3], [1, 2, 3], by({ 1: 100, 2: 110, 3: 50 })), [1, 2, 3])
  assert.deepEqual(settle([1, 2, 3], [1, 2, 3], by({ 1: 100, 2: 130, 3: 50 })), [2, 1, 3])
})

test('one clearly ahead rises the whole way', () => {
  assert.deepEqual(settle([1, 2, 3, 4], [1, 2, 3, 4], by({ 1: 40, 2: 30, 3: 20, 4: 900 })), [4, 1, 2, 3])
})

test('arrivals take their place, and who left makes room', () => {
  assert.deepEqual(settle([1, 2, 3], [1, 3, 9], by({ 1: 100, 3: 10, 9: 50 })), [1, 9, 3])
  assert.deepEqual(settle([], [1, 2, 3], by({ 1: 1, 2: 9, 3: 5 })), [2, 3, 1])
})

test('a held order moves nobody', () => {
  assert.deepEqual(hold([1, 2], [1, 2, 3], by({ 1: 1, 2: 500, 3: 200 })), [3, 1, 2])
})

test('figures are followed, not copied', () => {
  assert.equal(follow(undefined, 10, 1), 10)
  const v = follow(0, 100, 1)
  assert.ok(v > 15 && v < 30)
  assert.ok(follow(0, 100, 20) > 99)
})

test('servers spread along the column without touching', () => {
  assert.deepEqual(spread([40], 100, 10), [30])
  const y = spread([40, 60, 40], 100, 10)
  assert.ok(y[1]! >= y[0]! + 50 && y[2]! >= y[1]! + 70)
  assert.deepEqual(spread([], 100, 10), [])
})
