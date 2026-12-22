// "Check now" (Security › Protection, Audit › Health): agents look at their protections and run the health
// check at once, and try again what could not be set up - by themselves they do that a day later.
import { CheckNow, post } from './api'
import { t, tCount } from './i18n.ts'
import { toast, toastError } from './ui'

/** Asks servers to check now (none given: all of them), and says how that went. */
export async function checkNow(servers: number[] = []): Promise<void> {
  try {
    const r = await post<CheckNow>('/api/security/check', { servers })
    if (r.asked.length) toast(tCount(r.asked.length, '{n} server is checking. What it finds shows here shortly.', '{n} servers are checking. What they find shows here shortly.'))
    else toastError(new Error(r.skipped.length ? r.skipped.map((x) => `${x.name} ${x.why}`).join(' · ') : t('No servers yet')))
  } catch (e) {
    toastError(e)
  }
}
