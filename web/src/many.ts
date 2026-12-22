// The same change for many things: a few requests at a time, and what could not be done said by name.

import { errText } from './ui'
import { t } from './i18n.ts'

export interface Failed {
  name: string
  error: unknown
}

/** Runs do for every item, four at a time, and answers which failed. */
export async function inTurn<T extends { name: string }>(items: T[], run: (item: T) => Promise<unknown>): Promise<Failed[]> {
  const failed: Failed[] = []
  const queue = [...items]
  const worker = async () => {
    for (let x = queue.shift(); x; x = queue.shift()) {
      try {
        await run(x)
      } catch (error) {
        failed.push({ name: x.name, error })
      }
    }
  }
  await Promise.all([worker(), worker(), worker(), worker()])
  return failed
}

export const failedText = (failed: Failed[]) => t('Not changed: {list}', { list: failed.map((f) => `${f.name} (${errText(f.error)})`).join(', ') })
