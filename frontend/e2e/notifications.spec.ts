// News reaching two people in two browsers, at once and without a reload: through the real proxy, over the live
// connection. Then what one of them does with it.
import { type Page, expect, test } from '@playwright/test'

import { digits, join, messageTo, watch } from './helpers'

const password = 'a first long password'

const bell = (page: Page, unread: number) => page.getByRole('button', { name: `Notifications, ${unread} unread` })

test('hear of an invitation at once, answer it in the application, and choose what to receive', async ({ page, request, browser }) => {
  test.setTimeout(120_000)
  const problems = await watch(page)
  const owner = await join(page, request, password)
  await expect(bell(page, 1)).toBeVisible() // the welcome

  const context = await browser.newContext()
  const other = await context.newPage()
  const otherProblems = await watch(other)
  const invitee = await join(other, request, password)
  await expect(bell(other, 1)).toBeVisible()

  const team = `Signals ${digits(5)}`
  await page.goto('/settings/teams')
  await page.getByRole('button', { name: 'Create team' }).click()
  await page.getByRole('dialog', { name: 'Create a team' }).getByLabel('Name').fill(team)
  await page.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1, name: team })).toBeVisible()

  // The other person is looking at something else when it happens.
  await other.goto('/settings/teams')
  await expect(other.getByRole('button', { name: 'Create team' })).toBeVisible()
  await page.getByRole('link', { name: 'Members', exact: true }).click()
  await page.getByRole('button', { name: 'Invite member' }).click()
  await page.getByRole('dialog', { name: 'Invite member' }).getByLabel('Email').fill(invitee)
  await page.getByRole('button', { name: 'Send invitation' }).click()

  // Sooner than the minute after which a screen would look by itself.
  await expect(bell(other, 2)).toBeVisible({ timeout: 10_000 })
  const invitation = other.getByRole('group', { name: `Invitation to ${team}` })
  await expect(invitation).toBeVisible()
  await invitation.getByRole('button', { name: 'Accept' }).click()
  await expect(other.getByRole('heading', { level: 1, name: team })).toBeVisible()

  await expect(bell(page, 2)).toBeVisible({ timeout: 10_000 })
  await bell(page, 2).click()
  await page.getByRole('menuitem', { name: /Nia Park joined/ }).click()
  await expect(page).toHaveURL(/\/members$/)
  await expect(bell(page, 1)).toBeVisible()
  await messageTo(request, owner, /Nia Park accepted your invitation|Nia Park joined|is now in/)

  // Turned off, the email stops; inside the application the news still comes.
  await other.goto('/settings/notifications')
  const email = other.getByRole('switch', { name: 'Teams: Email' })
  await expect(email).toBeChecked()
  await expect(other.getByRole('switch', { name: 'Security alerts: Email' })).toBeDisabled()
  await email.click()
  await expect(email).not.toBeChecked()
  await other.reload()
  await expect(other.getByRole('switch', { name: 'Teams: Email' })).not.toBeChecked()

  await page.getByRole('row').filter({ hasText: invitee }).getByRole('button', { name: /^Actions for/ }).click()
  await page.getByRole('menuitem', { name: 'Remove' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Remove' }).click()
  // The welcome, the invitation and the removal; accepting did not read the invitation.
  await expect(bell(other, 3)).toBeVisible({ timeout: 10_000 })

  await other.goto('/notifications')
  const removed = other.getByRole('row').filter({ hasText: `You were removed from ${team}` })
  await expect(removed).toBeVisible()
  await other.getByRole('button', { name: 'Mark all as read' }).click()
  await expect(bell(other, 0)).toBeVisible()
  await removed.getByRole('button', { name: /^Actions for/ }).click()
  await other.getByRole('menuitem', { name: 'Archive' }).click()
  await expect(removed).toHaveCount(0)
  await other.getByRole('link', { name: 'Archived' }).click()
  await expect(removed).toBeVisible()

  expect([...problems, ...otherProblems]).toEqual([])
  await context.close()
})
