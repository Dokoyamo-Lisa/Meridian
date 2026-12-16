import { test } from 'node:test'
import assert from 'node:assert/strict'
import { dayLabel, describe, outcome } from '../src/auditwords.ts'

const names = (id: number) => (id === 3 ? 'Tokyo' : undefined)

test('a change reads as a sentence, not as an API route', () => {
  assert.deepEqual(describe('PATCH', '/api/nodes/{id}', { nod: '12' }), { what: 'Changed protocol #12', where: '' })
  assert.deepEqual(describe('DELETE', '/api/users/{id}', { user: '7' }), { what: 'Removed user #7', where: '' })
  assert.deepEqual(describe('POST', '/api/users', {}), { what: 'Added user', where: '' })
  assert.deepEqual(describe('PUT', '/api/settings', {}), { what: 'Changed settings', where: '' })
})

test('the server a change concerns is named once, by its name when known', () => {
  assert.deepEqual(describe('POST', '/api/servers/{id}/nodes', { server: '3' }, names), { what: 'Added protocol', where: 'Tokyo' })
  assert.deepEqual(describe('POST', '/api/servers/{id}/rotate-token', { server: '4' }, names), { what: 'Renewed the agent key', where: 'server #4' })
  assert.deepEqual(describe('PATCH', '/api/servers/{id}', { server: '3' }, names), { what: 'Changed server #3', where: 'Tokyo' })
})

test('deeds at the end of a route read as what was done', () => {
  assert.deepEqual(describe('POST', '/api/servers/restart-all', {}), { what: 'Restarted everything', where: '' })
  assert.deepEqual(describe('POST', '/api/users/{id}/{action}', { user: '7', action: 'pause' }), { what: 'Paused · user #7', where: '' })
  assert.deepEqual(describe('POST', '/api/forward-grants/{id}/reset-usage', { 'forward-grant': '2' }), { what: 'Reset the usage · forwarding authorization #2', where: '' })
})

test('what the servers did is summed up in a few words', () => {
  assert.deepEqual(outcome(400, []), { label: 'Refused', tone: 'crit' })
  assert.deepEqual(outcome(200, []), { label: 'Done', tone: 'good' })
  assert.deepEqual(outcome(200, [{ outcome: 'applied', server: 'A' }, { outcome: 'unchanged', server: 'B' }]), { label: 'Applied on 2 servers', tone: 'good' })
  assert.deepEqual(outcome(200, [{ outcome: 'applied', server: 'A' }, { outcome: 'pending', server: 'B' }]), { label: 'Waits for a restart on B', tone: 'warn' })
})

test('changes are listed under today, yesterday or their date', () => {
  const now = new Date(2026, 11, 16, 15, 0).getTime()
  assert.equal(dayLabel(new Date(2026, 11, 16, 1, 0).getTime() / 1000, now), 'Today')
  assert.equal(dayLabel(new Date(2026, 11, 15, 23, 0).getTime() / 1000, now), 'Yesterday')
})
