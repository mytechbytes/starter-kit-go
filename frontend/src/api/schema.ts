// The contract with the server: the shape of everything sent and received. Every answer is checked against it, so a
// server that differs is noticed at once and by name. The server's openapi.yaml describes its side.
import { z } from '@/lib/zod'

export const moment = z.string().min(1) // ISO 8601, such as "2026-11-28T09:30:00Z"

export const permission = z.object({
  key: z.string(), // "<scope>:<module>.<resource>.<action>", such as "platform:users.user.update"
  group: z.string(),
  label: z.string(),
  scope: z.enum(['platform', 'team', 'own']),
})

export const role = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string(),
  /** Built in: cannot be renamed or deleted. */
  system: z.boolean(),
  /** Its permissions cannot be changed, so that someone can always manage access. */
  locked: z.boolean(),
  /** A platform role is held by users; a team role is offered to every team. */
  scope: z.enum(['platform', 'team']),
  permissions: z.array(z.string()),
  /** Users, or for a team role memberships, that have it. */
  userCount: z.number(),
})

export const userStatus = z.enum(['pending', 'invited', 'active', 'suspended', 'deactivated'])

export const user = z.object({
  id: z.string(),
  name: z.string(),
  /** Null for someone who signs in by mobile number only. */
  email: z.string().nullable(),
  emailVerified: z.boolean(),
  roleId: z.string().nullable(),
  roleName: z.string(),
  status: userStatus,
  jobTitle: z.string().nullable(),
  phone: z.string().nullable(),
  avatarUrl: z.string().nullable(),
  lastActiveAt: moment.nullable(),
  createdAt: moment,
})

/** One of the signed-in person's teams. */
export const sessionTeam = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  isPersonal: z.boolean(),
  logoUrl: z.string().nullable(),
  roleId: z.string().nullable(),
  roleName: z.string(),
})

/** Who is signed in and what they may do. */
export const session = z.object({
  user,
  /** Where the person is, such as "Asia/Kolkata": moments are shown in this time zone. */
  timezone: z.string(),
  /** The language they chose to read in. */
  language: z.string(),
  /** Of the platform role: "platform:…" and "own:…". */
  permissions: z.array(z.string()),
  teams: z.array(sessionTeam),
  activeTeamId: z.string().nullable(),
  /** "team:…", in the active team only. */
  teamPermissions: z.array(z.string()),
  /** Set while someone else is viewing the application as this user. */
  support: z.object({ byName: z.string(), endsAt: z.string().min(1) }).nullable(),
})

export const providerName = z.enum(['google', 'microsoft', 'apple'])

export const authConfig = z.object({
  allowRegistration: z.boolean(),
  /** Optional registration fields this installation insists on. */
  requiredFields: z.array(z.enum(['lastName', 'email', 'company', 'jobTitle', 'country'])),
  /** Identity providers that are set up. */
  providers: z.array(providerName),
  /** Null where signing in by mobile number is switched off. */
  mobile: z
    .object({ defaultCountry: z.string(), countries: z.array(z.object({ code: z.string(), dialCode: z.string() })) })
    .nullable(),
  /** Passkeys can be used. */
  passkeys: z.boolean(),
  /** The optional modules the server is built with (docs/MODULES.md). */
  modules: z.array(z.string()),
  /** Null where no check that a person is asking is set up. */
  captcha: z.object({ siteKey: z.string() }).nullable(),
})

/** A question for the browser about a passkey. The answer goes back with the ceremony's token. */
export const passkeyCeremony = z.object({ ceremony: z.string(), options: z.record(z.string(), z.unknown()) })

export const passkeyList = z.object({
  /** False where passkeys cannot be used now: they are listed, and can be removed. */
  available: z.boolean(),
  items: z.array(z.object({ id: z.string(), name: z.string(), synced: z.boolean(), createdAt: moment, lastUsedAt: moment.nullable() })),
})

export const waitingSecondStep = z.object({ passkey: z.boolean() })

/** Where a step of signing in or joining has led. `session` comes with "signed_in". */
export const authResult = z.object({
  status: z.enum(['signed_in', 'verification_required', 'registration_required', 'verified', 'mfa_required']),
  session: session.optional(),
})

/** What an emailed link confirms: a new account, an address added to one, or an account's new address. */
export const emailLink = z.object({ email: z.string(), purpose: z.enum(['register', 'add', 'change', 'recover']) })

export type PasskeyList = z.infer<typeof passkeyList>
export type PasskeyCeremony = z.infer<typeof passkeyCeremony>

export const codeSent = z.object({ phone: z.string(), resendAfterSeconds: z.number(), expiresInSeconds: z.number() })

/** Someone who has proved a number or a provider sign-in and has a few details to give. */
export const pendingRegistration = z.object({
  method: z.enum(['otp', 'google', 'microsoft', 'apple']),
  email: z.string(),
  /** The provider vouches for the address, so it cannot be changed. */
  emailLocked: z.boolean(),
  phone: z.string(),
  firstName: z.string(),
  lastName: z.string(),
  requiredFields: z.array(z.string()),
})

/** A provider waiting to be connected to an account that exists. */
export const waitingLink = z.object({ provider: providerName, email: z.string() })

/** Whose password a reset link changes. */
export const resetLink = z.object({ email: z.string() })

/** What an invitation link offers. */
export const invitation = z.object({ email: z.string(), name: z.string(), roleName: z.string() })

const day = z.string().regex(/^\d{4}-\d{2}-\d{2}$/) // such as "2026-11-28"

/** A further profile field this installation asks for. */
export const profileField = z.object({
  key: z.string(),
  label: z.string(),
  type: z.enum(['text', 'number', 'date', 'select']),
  options: z.array(z.string()).optional(),
  required: z.boolean(),
})

/** One's own account, with the personal details that lists of users never carry. */
export const profile = z.object({
  user,
  firstName: z.string(),
  lastName: z.string(),
  company: z.string().nullable(),
  timezone: z.string(),
  language: z.string(),
  country: z.string().nullable(),
  address: z.string().nullable(),
  city: z.string().nullable(),
  postcode: z.string().nullable(),
  dateOfBirth: day.nullable(),
  customFields: z.record(z.string(), z.string()),
  fields: z.array(profileField),
  completion: z.object({ percent: z.number(), missing: z.array(z.string()) }),
})

export const securityOverview = z.object({
  hasPassword: z.boolean(),
  email: z.string().nullable(),
  emailVerified: z.boolean(),
  /** A new address waiting for its link to be followed. */
  pendingEmail: z.string().nullable(),
  phone: z.string().nullable(),
  /** Lets an account without a password make sensitive changes now. */
  recentSignIn: z.boolean(),
  twoStep: z.object({ enabled: z.boolean(), enabledAt: moment.nullable(), recoveryCodesLeft: z.number() }),
  connections: z.array(
    z.object({ provider: z.enum(['google', 'microsoft', 'apple']), email: z.string().nullable(), connectedAt: moment, lastUsedAt: moment.nullable() }),
  ),
  providers: z.array(z.enum(['google', 'microsoft', 'apple'])),
})

/** Somewhere the person is signed in. */
export const sessionInfo = z.object({
  id: z.string(),
  current: z.boolean(),
  method: z.string(),
  browser: z.string(),
  os: z.string(),
  device: z.string(),
  ip: z.string(),
  remember: z.boolean(),
  createdAt: moment,
  lastActiveAt: moment,
})

export const loginAttempt = z.object({
  id: z.string(),
  method: z.string(),
  success: z.boolean(),
  reason: z.string(),
  browser: z.string(),
  os: z.string(),
  ip: z.string(),
  at: moment,
})

export const securityEvent = z.object({ id: z.string(), action: z.string(), browser: z.string(), os: z.string(), ip: z.string(), at: moment })

/** What an authenticator app is set up with. */
export const enrollment = z.object({ secret: z.string(), url: z.string(), qr: z.string() })

export const recoveryCodes = z.object({ recoveryCodes: z.array(z.string()) })

/** Something that happened to an account, such as who "updated this profile". */
export const activityEntry = z.object({ id: z.string(), actor: z.string(), action: z.string(), at: moment })

/** The ways a message is worded. */
export const channel = z.enum(['in_app', 'email', 'sms'])
/** The ways news can reach someone: a browser shows what is worded for inside the application. */
export const preferenceChannel = z.enum([...channel.options, 'push'])

/** Something one was told inside the application. */
export const notification = z.object({
  id: z.string(),
  category: z.string(),
  event: z.string(),
  title: z.string(),
  body: z.string(),
  /** A path within the application. */
  link: z.string().nullable(),
  teamId: z.string().nullable(),
  read: z.boolean(),
  archived: z.boolean(),
  createdAt: moment,
})

/** What one has chosen to receive: for each kind of news, the ways it can come. */
export const notificationPreferences = z.object({
  categories: z.array(
    z.object({
      key: z.string(),
      label: z.string(),
      description: z.string(),
      channels: z.array(
        z.object({
          channel: preferenceChannel,
          enabled: z.boolean(),
          /** Cannot be changed. */
          locked: z.boolean(),
          /** Cannot be used now, such as texts without a number. */
          unavailable: z.boolean(),
        }),
      ),
    }),
  ),
})

/** An invitation to one's own address. */
export const myInvitation = z.object({
  id: z.string(),
  teamId: z.string(),
  teamName: z.string(),
  roleName: z.string(),
  invitedBy: z.string(),
  expiresAt: moment,
})

const wording = z.object({ subject: z.string(), body: z.string() })

/** One message on one channel, as an administrator words it. */
export const messageTemplate = wording.extend({
  /** The language this wording is in. */
  language: z.string(),
  event: z.string(),
  channel,
  category: z.string(),
  name: z.string(),
  /** Someone has put their own wording in place of the built-in one. */
  changed: z.boolean(),
  updatedAt: moment.nullable(),
  builtIn: wording,
  variables: z.array(z.object({ name: z.string(), example: z.string() })),
  /** Placeholders the body cannot leave out. */
  required: z.array(z.string()),
})

export const templatePreview = wording




/** One page of a list. */
export const listOf = <T extends z.ZodType>(item: T) =>
  z.object({ items: z.array(item), total: z.number(), page: z.number(), pageSize: z.number() })

export const itemsOf = <T extends z.ZodType>(item: T) => z.object({ items: z.array(item) })

/** The body of every refusal (status 400 and above). `fields` names inputs, each with what is wrong with it. */
export const failure = z.object({
  error: z.object({ code: z.string().optional(), message: z.string(), fields: z.record(z.string(), z.string()).optional() }),
})

export type Permission = z.infer<typeof permission>
export type Role = z.infer<typeof role>
export type User = z.infer<typeof user>
export type UserStatus = z.infer<typeof userStatus>
export type Session = z.infer<typeof session>
export type AuthConfig = z.infer<typeof authConfig>
export type AuthResult = z.infer<typeof authResult>
export type ProviderName = z.infer<typeof providerName>
export type PendingRegistration = z.infer<typeof pendingRegistration>
export type SessionTeam = z.infer<typeof sessionTeam>
export type Settings = z.infer<typeof settings>
export type Profile = z.infer<typeof profile>
export type ProfileField = z.infer<typeof profileField>
export type SecurityOverview = z.infer<typeof securityOverview>
export type SessionInfo = z.infer<typeof sessionInfo>
export type LoginAttempt = z.infer<typeof loginAttempt>
export type SecurityEvent = z.infer<typeof securityEvent>
export type Enrollment = z.infer<typeof enrollment>
export type ActivityEntry = z.infer<typeof activityEntry>
export type Notice = z.infer<typeof notification>
export type Channel = z.infer<typeof channel>
export type PreferenceChannel = z.infer<typeof preferenceChannel>
/** Whether notifications can be pushed to browsers, with what key, and the person's own that take them. */
export const pushState = z.object({
  available: z.boolean(),
  publicKey: z.string(),
  devices: z.array(z.object({ id: z.string(), name: z.string(), createdAt: moment, current: z.boolean() })),
})
export type PushState = z.infer<typeof pushState>
export type NotificationPreferences = z.infer<typeof notificationPreferences>
export type MyInvitation = z.infer<typeof myInvitation>
export type MessageTemplate = z.infer<typeof messageTemplate>
export type DashboardData = z.infer<typeof dashboard>

/** A team as one of its members sees it. */
export const team = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  description: z.string().nullable(),
  logoUrl: z.string().nullable(),
  isPersonal: z.boolean(),
  isOwner: z.boolean(),
  ownerName: z.string(),
  roleId: z.string().nullable(),
  roleName: z.string(),
  memberCount: z.number(),
  /** Set while the team is put away: it can be looked at, and nothing in it changed. */
  archivedAt: moment.nullable(),
  joinedAt: moment,
  createdAt: moment,
})

/** One team, with what the signed-in person may do in it. */
export const teamDetail = team.extend({
  memberId: z.string(),
  /** "team:…" */
  permissions: z.array(z.string()),
  /** What a new invitation starts with. */
  defaultRoleId: z.string(),
  invitationDays: z.number(),
})

export const memberStatus = z.enum(['active', 'suspended', 'removed', 'invited', 'expired'])

/** A line of a team's members: a membership, or an invitation not yet answered. */
export const teamPerson = z.object({
  /** The membership's or the invitation's, as `kind` says. */
  id: z.string(),
  kind: z.enum(['member', 'invitation']),
  userId: z.string().nullable(),
  /** Empty for an invitation. */
  name: z.string(),
  email: z.string().nullable(),
  avatarUrl: z.string().nullable(),
  status: memberStatus,
  roleId: z.string().nullable(),
  roleName: z.string(),
  isOwner: z.boolean(),
  isYou: z.boolean(),
  /** Whether this membership is one the signed-in person may change; each change also needs its permission. */
  manageable: z.boolean(),
  joinedAt: moment.nullable(),
  expiresAt: moment.nullable(),
  suspendedAt: moment.nullable(),
  removedAt: moment.nullable(),
  addedBy: z.string(),
  lastActiveAt: moment.nullable(),
})

export const invitationStatus = z.enum(['pending', 'expired', 'accepted', 'rejected', 'cancelled'])

export const teamInvitation = z.object({
  id: z.string(),
  email: z.string(),
  roleId: z.string().nullable(),
  roleName: z.string(),
  status: invitationStatus,
  invitedBy: z.string(),
  expiresAt: moment,
  sentCount: z.number(),
  lastSentAt: moment,
  respondedAt: moment.nullable(),
  createdAt: moment,
})

/** What a team invitation's link offers. */
export const teamOffer = z.object({
  email: z.string(),
  teamId: z.string(),
  teamName: z.string(),
  roleName: z.string(),
  invitedBy: z.string(),
  expiresAt: moment,
  /** Whether to sign in or to create an account. */
  hasAccount: z.boolean(),
})

export const teamRole = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string(),
  /** Every team has it, so no team changes it. */
  isShared: z.boolean(),
  /** The owner's: only ownership gives it. */
  isLocked: z.boolean(),
  permissions: z.array(z.string()),
  memberCount: z.number(),
  /** What the signed-in person may do with it. */
  assignable: z.boolean(),
  editable: z.boolean(),
  deletable: z.boolean(),
})

/** A team's roles, and what a role of its own may hold. */
export const teamRoles = z.object({
  items: z.array(teamRole),
  permissions: z.array(
    z.object({
      permission: z.string(),
      module: z.string(),
      resource: z.string(),
      action: z.string(),
      label: z.string(),
      grantable: z.boolean(),
    }),
  ),
})

export type Team = z.infer<typeof team>
export type TeamDetail = z.infer<typeof teamDetail>
export type TeamPerson = z.infer<typeof teamPerson>
export type MemberStatus = z.infer<typeof memberStatus>
export type TeamInvitation = z.infer<typeof teamInvitation>
export type InvitationStatus = z.infer<typeof invitationStatus>
export type TeamOffer = z.infer<typeof teamOffer>
export type TeamRole = z.infer<typeof teamRole>
export type TeamRoles = z.infer<typeof teamRoles>

// Administration.

/** Every setting of the installation. It is saved whole. */
export const settings = z.object({
  workspaceName: z.string(),
  supportEmail: z.string(),
  /** What a new account starts with. */
  timezone: z.string(),
  language: z.string(),
  allowRegistration: z.boolean(),
  requireEmailVerification: z.boolean(),
  createPersonalTeam: z.boolean(),
  requiredFields: z.array(z.enum(['lastName', 'email', 'company', 'jobTitle', 'country'])),
  sessionTimeoutMinutes: z.number(),
  /** Who may be added to a team without an invitation. */
  teamDirectAdd: z.enum(['known', 'any']),
  defaultPlatformRoleId: z.string(),
  defaultTeamRoleId: z.string(),
  formerOwnerRoleId: z.string(),
  termsVersion: z.string(),
  privacyVersion: z.string(),
  profileFields: z.array(profileField),
})

/** One account as an administrator sees it. */
export const userDetail = z.object({
  user,
  firstName: z.string(),
  lastName: z.string(),
  company: z.string().nullable(),
  timezone: z.string(),
  language: z.string(),
  country: z.string().nullable(),
  /** The one asking may change this account. */
  /** Whether the one asking may view the application as this person. */
  viewable: z.boolean(),
  manageable: z.boolean(),
  twoStep: z.boolean(),
  providers: z.array(z.object({ provider: z.string(), email: z.string().nullable(), connectedAt: moment, lastUsedAt: moment.nullable() })),
  consents: z.array(z.object({ document: z.string(), version: z.string(), acceptedAt: moment })),
  registration: z.object({
    /** Empty for someone who joined by themself. */
    addedBy: z.string(),
    invitedAt: moment.nullable(),
    invitationExpiresAt: moment.nullable(),
    acceptedAt: moment.nullable(),
    firstMethod: z.string(),
    firstSignInAt: moment.nullable(),
    emailVerifiedAt: moment.nullable(),
    phoneVerifiedAt: moment.nullable(),
  }),
  /** After a change only: a link went to the new address, and the account keeps the old one until it is followed. */
  emailProposed: z.boolean().optional(),
})

export const userTeam = z.object({
  memberId: z.string(),
  teamId: z.string(),
  teamName: z.string(),
  roleName: z.string(),
  status: z.string(),
  isOwner: z.boolean(),
  isPersonal: z.boolean(),
  joinedAt: moment.nullable(),
  archivedAt: moment.nullable(),
})

/** Something that happened, as administration lists it. */
export const happening = z.object({
  id: z.string(),
  action: z.string(),
  description: z.string(),
  /** Empty for what the program did itself. */
  actor: z.string(),
  targetName: z.string(),
  at: moment,
})

export const auditEntry = happening.extend({
  category: z.string(),
  actorId: z.string().nullable(),
  targetType: z.string(),
  targetId: z.string().nullable(),
  teamId: z.string().nullable(),
  teamName: z.string(),
  ip: z.string(),
  device: z.string(),
  metadata: z.record(z.string(), z.unknown()),
})

/** Someone who has a role: for a team role, in one team. */
export const roleHolder = z.object({
  userId: z.string(),
  name: z.string(),
  email: z.string().nullable(),
  status: z.string(),
  teamId: z.string().nullable(),
  teamName: z.string(),
  memberId: z.string().nullable(),
})

export const adminTeam = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string(),
  ownerId: z.string(),
  ownerName: z.string(),
  ownerEmail: z.string(),
  memberCount: z.number(),
  isPersonal: z.boolean(),
  planName: z.string(),
  archivedAt: moment.nullable(),
  createdAt: moment,
})

const growth = z.object({ trend: z.array(z.number()), change: z.number() })

export const dashboard = z.object({
  totals: z.object({ users: z.number(), activeUsers: z.number(), teams: z.number(), invitations: z.number() }),
  users: growth,
  teams: growth,
  registrations: z.array(z.object({ date: z.string(), current: z.number(), previous: z.number() })),
  signIns: z.object({ total: z.number(), change: z.number(), days: z.array(z.object({ date: z.string(), value: z.number() })) }),
  /** These four are null for someone who may not see them. */
  /** Money taken, where the server has a part that takes any: that part reads it. */
  payments: z.unknown().optional(),
  recentUsers: z.array(user).nullable(),
  activity: z.array(happening).nullable(),
  largestTeams: z.array(z.object({ id: z.string(), name: z.string(), members: z.number() })).nullable(),
  health: z.array(z.object({ name: z.string(), status: z.enum(['ok', 'degraded', 'down']), detail: z.string() })),
})

export type UserDetail = z.infer<typeof userDetail>
export type UserTeam = z.infer<typeof userTeam>
export type Happening = z.infer<typeof happening>
export type AuditEntry = z.infer<typeof auditEntry>
export type RoleHolder = z.infer<typeof roleHolder>
export type AdminTeam = z.infer<typeof adminTeam>

// Languages and the wording in each.
export const offeredLanguages = z.object({
  languages: z.array(z.object({ code: z.string(), name: z.string(), nativeName: z.string() })),
  default: z.string(),
})
export const screenWording = z.object({ platform: z.string(), language: z.string(), messages: z.record(z.string(), z.string()) })
export const platform = z.enum(['web', 'mobile', 'server'])
export const language = z.object({
  code: z.string(),
  name: z.string(),
  nativeName: z.string(),
  enabled: z.boolean(),
  progress: z.array(z.object({ platform, translated: z.number(), total: z.number() })),
})
export const translationState = z.enum(['shipped', 'changed', 'added', 'missing'])
export const translation = z.object({
  key: z.string(),
  english: z.string(),
  value: z.string(),
  shipped: z.string(),
  state: translationState,
  updatedAt: moment.nullable(),
})
export type OfferedLanguages = z.infer<typeof offeredLanguages>
export type Language = z.infer<typeof language>
export type Platform = z.infer<typeof platform>
export type Translation = z.infer<typeof translation>
export type TranslationState = z.infer<typeof translationState>

/** An account that was deleted and not yet erased. */
export const deletedUser = z.object({
  id: z.string(),
  name: z.string(),
  email: z.string().nullable(),
  phone: z.string().nullable(),
  roleName: z.string(),
  deletedAt: moment,
  /** False for a registration that was never confirmed. */
  restorable: z.boolean(),
})
export type DeletedUser = z.infer<typeof deletedUser>

/** A team that was deleted and can perhaps be brought back. */
export const deletedTeam = z.object({
  id: z.string(),
  name: z.string(),
  ownerName: z.string(),
  /** How many would come back with it. */
  memberCount: z.number(),
  deletedAt: moment,
  /** False while the owner's account is deleted. */
  restorable: z.boolean(),
})
export type DeletedTeam = z.infer<typeof deletedTeam>

/** An email or text message the application sent or means to send. */
export const delivery = z.object({
  id: z.string(),
  createdAt: moment,
  channel: z.enum(['email', 'sms', 'push']),
  destination: z.string(),
  event: z.string(),
  name: z.string(),
  userId: z.string().nullable(),
  userName: z.string(),
  status: z.enum(['pending', 'sending', 'sent', 'failed', 'skipped']),
  attempts: z.number(),
  lastError: z.string(),
  sentAt: moment.nullable(),
})
export type Delivery = z.infer<typeof delivery>

export const teamRoleChoice = z.object({ id: z.string(), name: z.string(), shared: z.boolean() })

/** Each feature's key, and whether it is on. */
export const featureStates = z.object({ features: z.record(z.string(), z.boolean()) })

/** A feature as administrators see it. */
export const featureFlag = z.object({
  key: z.string(),
  name: z.string(),
  description: z.string(),
  enabled: z.boolean(),
  /** One the program checks itself: it keeps its name and cannot be removed. */
  builtIn: z.boolean(),
  updatedAt: moment.nullable(),
  updatedBy: z.string(),
  /** On for some teams only: those named, those on a plan named, and a share of all. */
  targeted: z.boolean(),
  planIds: z.array(z.string()),
  teamIds: z.array(z.string()),
  percent: z.number(),
})
export type FeatureAudience = Pick<z.infer<typeof featureFlag>, 'targeted' | 'planIds' | 'teamIds' | 'percent'>
const choice = z.object({ id: z.string(), name: z.string() })
export const featureTargets = z.object({ plans: z.array(choice), teams: z.array(choice) })
export type FeatureFlag = z.infer<typeof featureFlag>
