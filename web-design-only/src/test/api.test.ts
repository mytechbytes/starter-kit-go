// The contract: data.json follows it, the demo server keeps its rules, and a real server is spoken to correctly.
import { afterEach, describe, expect, it, vi } from 'vitest'

import { demoData, rolesApi, usersApi } from '@/api'
import { request, setTransport, token, whenSignedOut } from '@/api/client'
import { queryList } from '@/api/mock/query'
import { httpTransport } from '@/api/transport'
import { z } from '@/lib/zod'
import data from '../../public/data.json'

const as = (id: string) => token.set(`demo.${id}`)

describe('data.json', () => {
  it('follows the contract', () => {
    const parsed = demoData.safeParse(data)
    expect(parsed.error?.issues ?? []).toEqual([])
  })

  it('holds together', () => {
    const roles = new Set(data.roles.map((r) => r.id))
    const keys = new Set(data.permissions.map((p) => p.key))
    expect(data.users.filter((u) => !roles.has(u.roleId))).toEqual([])
    expect(data.roles.flatMap((r) => r.permissions).filter((p) => !keys.has(p))).toEqual([])
    expect(new Set(data.users.map((u) => u.email)).size).toBe(data.users.length)
  })
})

describe('the demo server', () => {
  it('refuses what the role may not do, whatever the screen offers', async () => {
    as('u3')
    await expect(usersApi.bulk('delete', ['u4'])).rejects.toMatchObject({ status: 403 })
    await expect(rolesApi.setPermissions('viewer', ['users.delete'])).rejects.toMatchObject({ status: 403 })
  })

  it('lets nobody take more access than they have', async () => {
    as('u2') // a manager: edits users, but is no administrator
    await expect(usersApi.create({ name: 'X', email: 'x@example.com', roleId: 'admin' })).rejects.toMatchObject({ fields: { roleId: expect.any(String) } })
    await expect(usersApi.update('u1', { name: 'X', email: 'admin@example.com', roleId: 'admin' })).rejects.toMatchObject({ status: 403 })
    await expect(usersApi.bulk('disable', ['u1'])).rejects.toMatchObject({ status: 403 })
    as('u1')
    await rolesApi.setPermissions('manager', ['users.view', 'roles.view', 'roles.update'])
    as('u2')
    await expect(rolesApi.setPermissions('manager', ['users.view', 'roles.view', 'roles.update', 'users.delete'])).rejects.toMatchObject({ status: 403 })
  })

  it('protects your own account and the administrator', async () => {
    as('u1')
    await expect(usersApi.bulk('disable', ['u4', 'u1'])).rejects.toMatchObject({ status: 409 })
    expect((await usersApi.get('u4')).status).toBe('active') // all, or none
    await expect(rolesApi.setPermissions('admin', [])).rejects.toMatchObject({ status: 409 })
    await expect(rolesApi.remove('viewer')).rejects.toMatchObject({ status: 409 })
  })

  it('ends the session of a disabled user', async () => {
    as('u1')
    await usersApi.bulk('disable', ['u3'])
    as('u3')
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

describe('a real server', () => {
  afterEach(() => vi.unstubAllGlobals())
  const answer = (status: number, body: string) => vi.fn(async () => new Response(status === 204 ? null : body, { status }))

  it('is sent the query, the token and the headers it needs', async () => {
    const fetch = answer(200, JSON.stringify({ items: [], total: 0, page: 2, pageSize: 10 }))
    vi.stubGlobal('fetch', fetch)
    setTransport(httpTransport('https://api.example.test/v1'))
    token.set('abc')
    await usersApi.list({ page: 2, pageSize: 10, sort: '-name', search: 'a&b', filters: { role: 'admin', status: '' } })
    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit]
    expect(url).toBe('https://api.example.test/v1/users?page=2&pageSize=10&sort=-name&q=a%26b&role=admin')
    expect(init).toMatchObject({ method: 'GET', credentials: 'include' })
    expect(init.headers).toMatchObject({ Authorization: 'Bearer abc', 'X-Requested-With': 'XMLHttpRequest' })
  })

  it('has an answer of the wrong shape named', async () => {
    vi.stubGlobal('fetch', answer(200, '{"items": [{"id": 1}], "total": 1, "page": 1, "pageSize": 10}'))
    vi.spyOn(console, 'error').mockImplementation(() => {})
    setTransport(httpTransport('/api'))
    await expect(usersApi.list({ page: 1, pageSize: 10, sort: 'name', search: '', filters: {} })).rejects.toThrow('GET /users is not in the expected form (items.0.id')
  })

  it('has its refusals read, even when they are not JSON', async () => {
    setTransport(httpTransport('/api'))
    vi.stubGlobal('fetch', answer(422, '{"error": {"message": "No.", "fields": {"email": "Taken."}}}'))
    await expect(request('POST', '/users', null)).rejects.toMatchObject({ message: 'No.', fields: { email: 'Taken.' }, status: 422 })
    vi.stubGlobal('fetch', answer(502, '<html>Bad gateway</html>'))
    await expect(request('GET', '/x', z.object({}))).rejects.toMatchObject({ message: 'The server answered 502.' })
  })

  it('ends the session on 401, but not for a wrong password', async () => {
    const ended = vi.fn()
    whenSignedOut(ended)
    setTransport(httpTransport('/api'))
    vi.stubGlobal('fetch', answer(401, '{"error": {"message": "No."}}'))
    token.set('abc')
    await expect(request('POST', '/auth/login', null)).rejects.toBeTruthy()
    expect(ended).not.toHaveBeenCalled()
    await expect(request('GET', '/users', null)).rejects.toBeTruthy()
    expect(ended).toHaveBeenCalledOnce()
    expect(token.get()).toBeUndefined()
  })
})
