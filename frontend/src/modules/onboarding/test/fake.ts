// The getting-started checklists, as the server keeps them.
import { type Route, done, ok, refuse } from '@/test/fake-api/kit'
import { held } from '@/test/fake-api/teams'

/** Which checklists each person has put away, as "person team". */
const hidden = new Set<string>()

export const reset = () => hidden.clear()

export const routes: Route[] = [
  ['GET', '/onboarding', ({ db, me }) => {
    const self = me()
    const shared = db.teams.some((t) => !t.isPersonal && t.members.some((m) => m.userId === self.id && m.status === 'active'))
    return ok({
      steps: [{ key: 'profile', done: false }, { key: 'protect', done: false }, { key: 'team', done: shared }],
      dismissed: hidden.has(`${self.id} `),
    })
  }],
  ['POST', '/onboarding/dismiss', ({ me }) => {
    hidden.add(`${me().id} `)
    return done
  }],
  ['GET', '/teams/:id/onboarding', ({ db, me, params }) => {
    const self = me()
    const team = db.teams.find((t) => t.id === params[0])
    if (!team || !held(team, self.id).length) return refuse(404, 'There is nothing at this address.')
    const may = held(team, self.id)
    const open = !team.isPersonal && !team.archivedAt
    const steps = [
      ...(open && may.includes('team:teams.team.update') ? [{ key: 'describe', done: !!team.description }, { key: 'logo', done: !!team.logoUrl }] : []),
      ...(open && may.includes('team:members.member.invite') ? [{ key: 'invite', done: team.members.length > 1 || team.invitations.length > 0 }] : []),
    ]
    return ok({ steps, dismissed: hidden.has(`${self.id} ${team.id}`) })
  }],
  ['POST', '/teams/:id/onboarding/dismiss', ({ me, params }) => {
    hidden.add(`${me().id} ${params[0]}`)
    return done
  }],
]
