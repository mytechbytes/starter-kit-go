// The places in the core's screens that modules fill: what is said above every page and on the sign-in screens, parts of
// some pages, and the bar above them.
import type { Page } from '@/app.config'
import type { Panel } from '@/core/module'
import { added, modules, once, useModuleCheck } from '@/core/modules'

const notices = once(() => added('notices').sort((a, b) => a.order - b.order))
const panels = once(() => added('panels'))

function Said({ among }: { among: ReturnType<typeof notices> }) {
  const { has } = useModuleCheck()
  return among.map(({ module, order, Show }) => has(module) && <Show key={`${module} ${order}`} />)
}

export const ModuleNotices = () => <Said among={notices()} />

export const SignInNotices = () => <Said among={notices().filter((notice) => notice.signIn)} />

export function ModulePanels({ place, teamId = '', data }: { place: Panel['place']; teamId?: string; data?: unknown }) {
  const { has } = useModuleCheck()
  return panels().map((panel, at) => panel.place === place && has(panel.module) && <panel.Show key={`${panel.module} ${at}`} teamId={teamId} data={data} />)
}

export function ModuleTopBar({ pages }: { pages: Page[] }) {
  const { has } = useModuleCheck()
  return modules.map(({ name, TopBar }) => TopBar && has(name) && <TopBar key={name} pages={pages} />)
}
