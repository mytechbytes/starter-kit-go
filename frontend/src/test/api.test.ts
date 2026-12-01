// The contract: the screens speak to the server as agreed, and the tests' stand-in keeps the rules a server keeps.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { authApi, rolesApi, usersApi } from '@/api'
import { request, setTransport, whenSignedOut } from '@/api/client'
import { may } from '@/auth/permissions'
import { z } from '@/lib/zod'

import { fakeData, raw } from './fake-api/data'
import { queryList } from './fake-api/query'
import { actAs } from './fake-api/server'

describe('the stand-in server’s data', () => {
  it('follows the contract', () => {
    expect(fakeData.safeParse(raw).error?.issues ?? []).toEqual([])
  })

  it('holds together, using the permissions the screens ask about', () => {
    const data = fakeData.parse(raw)
    const roles = new Set(data.roles.map((r) => r.id))
    const keys = new Set(data.permissions.map((p) => p.key))
    expect(data.users.filter((u) => !roles.has(u.roleId))).toEqual([])
    expect(data.roles.flatMap((r) => r.permissions).filter((p) => !keys.has(p))).toEqual([])
    expect(Object.values(may).filter((p) => !keys.has(p))).toEqual([])
    expect(new Set(data.users.map((u) => u.email)).size).toBe(data.users.length)
  })
})

/** The rest of an account's form. */
const details = { firstName: '', lastName: '', jobTitle: '', company: '' }

describe('the stand-in server', () => {
  it('refuses what the role may not do, whatever the screen offers', async () => {
    actAs('u3')
    await expect(usersApi.bulk('delete', ['u4'])).rejects.toMatchObject({ status: 403 })
    await expect(rolesApi.setPermissions('viewer', [may.deleteUsers])).rejects.toMatchObject({ status: 403 })
  })

  it('lets nobody take more access than they have', async () => {
    actAs('u2') // a manager: edits users, but is no administrator
    await expect(usersApi.create({ name: 'X', email: 'x@example.com', roleId: 'admin' })).rejects.toMatchObject({ fields: { roleId: expect.any(String) } })
    await expect(usersApi.update('u1', { ...details, name: 'X', email: 'admin@example.com', roleId: 'admin' })).rejects.toMatchObject({ status: 403 })
    await expect(usersApi.bulk('deactivate', ['u1'])).rejects.toMatchObject({ status: 403 })
    actAs('u1')
    const manager = [may.viewUsers, may.viewRoles, may.updateRoles]
    await rolesApi.setPermissions('manager', manager)
    actAs('u2')
    await expect(rolesApi.setPermissions('manager', [...manager, may.deleteUsers])).rejects.toMatchObject({ status: 403 })
  })

  it('protects your own account and the administrator', async () => {
    actAs('u1')
    await expect(usersApi.bulk('deactivate', ['u4', 'u1'])).rejects.toMatchObject({ status: 403 })
    expect((await usersApi.get('u4')).user.status).toBe('active') // all, or none
    await expect(rolesApi.setPermissions('admin', [])).rejects.toMatchObject({ status: 403 })
    await expect(rolesApi.remove('viewer')).rejects.toMatchObject({ status: 403 })
  })

  it('ends the session of a deactivated user', async () => {
    actAs('u1')
    await usersApi.bulk('deactivate', ['u3'])
    actAs('u3')
    await expect(usersApi.get('u3')).rejects.toMatchObject({ status: 401 })
  })

  it('pages, searches, filters and orders, with empty values last', () => {
    const rows = [{ name: 'Beta', size: 2, kind: 'x' }, { name: 'alpha', size: 10, kind: 'y' }, { name: 'Gamma', size: null, kind: 'x' }]
    const listing = { text: (r: (typeof rows)[0]) => r.name, filters: { kind: (r: (typeof rows)[0]) => r.kind }, sorts: { size: (r: (typeof rows)[0]) => r.size } }
    const names = (query: Record<string, string>) => queryList(rows, query, listing).items.map((r) => r.name).join(' ')
    expect(names({ sort: 'size' })).toBe('Beta alpha Gamma')
    expect(names({ sort: '-size' })).toBe('alpha Beta Gamma')
    expect(names({ q: 'AMM' })).toBe('Gamma')
    expect(names({ kind: 'x', page: '2', pageSize: '1' })).toBe('Gamma')
  })
})

describe('over the network', () => {
  beforeEach(() => setTransport())
  afterEach(() => vi.unstubAllGlobals())

  const reply = (status: number, body = '') => new Response(status === 204 ? null : body, { status })
  const refusal = '{"error": {"code": "unauthorized", "message": "Please sign in."}}'
  /** Answers each path with its replies in turn, repeating the last, and notes what was asked. */
  function server(replies: Record<string, (() => Response)[]>) {
    const asked: string[] = []
    const fetch = vi.fn(async (url: string, init: RequestInit) => {
      const path = url.replace('/api/v1', '').split('?')[0]
      asked.push(`${init.method} ${path}`)
      const queue = replies[path]
      if (!queue) throw new Error(`unexpected ${path}`)
      return (queue.length > 1 ? queue.shift()! : queue[0])()
    })
    vi.stubGlobal('fetch', fetch)
    return { asked, fetch }
  }

  it('sends the query, the cookies and the header changes need, and no token', async () => {
    const { fetch } = server({ '/admin/users': [() => reply(200, JSON.stringify({ items: [], total: 0, page: 2, pageSize: 10 }))] })
    await usersApi.list({ page: 2, pageSize: 10, sort: '-name', search: 'a&b', filters: { role: 'admin', status: '' } })
    const [url, init] = fetch.mock.calls[0]
    expect(url).toBe('/api/v1/admin/users?page=2&pageSize=10&sort=-name&q=a%26b&role=admin')
    expect(init).toMatchObject({ method: 'GET', credentials: 'same-origin' })
    expect(init.headers).toEqual({ Accept: 'application/json', 'X-Requested-With': 'XMLHttpRequest', 'Accept-Language': 'en' })
  })

  it('has an answer of the wrong shape named', async () => {
    server({ '/admin/users': [() => reply(200, '{"items": [{"id": 1}], "total": 1, "page": 1, "pageSize": 10}')] })
    vi.spyOn(console, 'error').mockImplementation(() => {})
    await expect(usersApi.list({ page: 1, pageSize: 10, sort: 'name', search: '', filters: {} })).rejects.toThrow('GET /admin/users is not in the expected form (items.0.id')
  })

  it('has its refusals read, even when they are not JSON', async () => {
    server({
      '/admin/users': [() => reply(422, '{"error": {"code": "validation_failed", "message": "No.", "fields": {"email": "Taken."}}}')],
      '/x': [() => reply(502, '<html>Bad gateway</html>')],
    })
    await expect(request('POST', '/admin/users', null)).rejects.toMatchObject({ message: 'No.', fields: { email: 'Taken.' }, status: 422, code: 'validation_failed' })
    await expect(request('GET', '/x', z.object({}))).rejects.toMatchObject({ message: 'The server answered 502.' })
  })

  it('renews an expired sign-in and sends the request again', async () => {
    const ended = vi.fn()
    whenSignedOut(ended)
    const { asked } = server({ '/thing': [() => reply(401, refusal), () => reply(204)], '/auth/refresh': [() => reply(204)] })
    await expect(request('POST', '/thing', null)).resolves.toBeUndefined()
    expect(asked).toEqual(['POST /thing', 'POST /auth/refresh', 'POST /thing'])
    expect(ended).not.toHaveBeenCalled()
  })

  it('renews once for requests refused together', async () => {
    const { asked } = server({
      '/a': [() => reply(401, refusal), () => reply(204)],
      '/b': [() => reply(401, refusal), () => reply(204)],
      '/auth/refresh': [() => reply(204)],
    })
    await Promise.all([request('GET', '/a', null), request('GET', '/b', null)])
    expect(asked.filter((a) => a === 'POST /auth/refresh')).toHaveLength(1)
  })

  it('ends the session when it cannot be renewed', async () => {
    const ended = vi.fn()
    whenSignedOut(ended)
    const { asked } = server({ '/thing': [() => reply(401, refusal)], '/auth/refresh': [() => reply(401, refusal)] })
    await expect(request('GET', '/thing', null)).rejects.toMatchObject({ status: 401 })
    expect(asked).toEqual(['GET /thing', 'POST /auth/refresh'])
    expect(ended).toHaveBeenCalledOnce()
  })

  it('keeps the session when renewing fails for another reason', async () => {
    const ended = vi.fn()
    whenSignedOut(ended)
    server({ '/thing': [() => reply(401, refusal)], '/auth/refresh': [() => reply(503)] })
    await expect(request('GET', '/thing', null)).rejects.toMatchObject({ status: 503 })
    expect(ended).not.toHaveBeenCalled()
  })

  it('gives up after one renewal', async () => {
    const { asked } = server({ '/thing': [() => reply(401, refusal)], '/auth/refresh': [() => reply(204)] })
    await expect(request('GET', '/thing', null)).rejects.toMatchObject({ status: 401 })
    expect(asked).toHaveLength(3)
  })

  it('takes a wrong password as just that', async () => {
    const ended = vi.fn()
    whenSignedOut(ended)
    const { asked } = server({ '/auth/login': [() => reply(401, refusal)] })
    await expect(authApi.signIn({ email: 'a@example.com', password: 'x' })).rejects.toMatchObject({ status: 401 })
    expect(asked).toEqual(['POST /auth/login'])
    expect(ended).not.toHaveBeenCalled()
  })

  it('does not try to renew a session while signing in by code', async () => {
    const { asked } = server({ '/auth/otp/verify': [() => reply(422, '{"error": {"code": "invalid_code", "message": "Wrong."}}')] })
    await expect(request('POST', '/auth/otp/verify', null, { body: {} })).rejects.toMatchObject({ code: 'invalid_code', status: 422 })
    expect(asked).toEqual(['POST /auth/otp/verify'])
  })

  it('says when the server cannot be reached', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.reject(new TypeError('offline'))))
    await expect(request('GET', '/thing', null)).rejects.toMatchObject({ message: 'Cannot reach the server.', status: 0 })
  })
})
