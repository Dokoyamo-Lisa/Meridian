// The panel's events as a list: what happened, how bad it was, and when - each leading to its server or
// user. Light on purpose: the home page and a server's page draw it without the Monitor's code.

import { PanelEvent } from '../api'
import { Ago } from '../ui'

export function EventList(props: { events: PanelEvent[] }) {
  return (
    <div class="list">
      {props.events.map((e) => {
        const href = e.user_id ? `/users/${e.user_id}` : e.server_id ? `/servers/${e.server_id}` : ''
        return (
          <a class={'li' + (href ? ' click' : '')} href={href || undefined}>
            <span class={'dot ' + (e.level === 'crit' ? 'crit' : e.level === 'warn' ? 'warn' : '')} />
            <span class="grow">{e.message}</span>
            <span class="when">
              <Ago ts={e.ts} />
            </span>
          </a>
        )
      })}
    </div>
  )
}
