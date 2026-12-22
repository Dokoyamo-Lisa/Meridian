// Where Monitor's records went when they moved to Audit: links kept from before still land on them.

/** The Audit address for a Monitor address that moved, or '' when it is still Monitor's. */
export function movedToAudit(query: URLSearchParams): string {
  const tab = query.get('tab') || ''
  const view = query.get('view') || ''
  const to = (name: string) => {
    const q = new URLSearchParams({ tab: name })
    const server = query.get('server')
    if (server) q.set('server', server)
    return '/audit?' + q
  }
  if (tab === 'health') return '/audit?' + query
  if (tab === 'events') return to('events')
  if (tab === 'sites' || tab === 'dests') return to('sites')
  if (tab === 'blocks') return to('blocked')
  if (tab === 'ips') return to('addresses')
  if (tab === 'users' || tab === 'history') {
    if (view === 'dests') return to('sites')
    if (view === 'blocks') return to('blocked')
    if (view === 'ips' || tab === 'history') return to('addresses')
  }
  return ''
}
