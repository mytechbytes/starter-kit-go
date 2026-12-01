package notifications

import (
	"cmp"
	"maps"
	"slices"
)

// Event names why someone is told something.
type Event string

const (
	Welcome Event = "account.welcome"

	VerifyRegistration Event = "auth.verify_registration"
	ConfirmEmail       Event = "auth.confirm_email"
	ResetPassword      Event = "auth.reset_password"
	AccountExists      Event = "auth.account_exists"
	AccountInvitation  Event = "account.invitation"
	SignInCode         Event = "auth.sign_in_code"

	PasswordChanged   Event = "auth.password_changed"
	IdentityConnected Event = "auth.identity_connected"
	IdentityRemoved   Event = "auth.identity_removed"
	EmailChanged      Event = "auth.email_changed"
	PhoneChanged      Event = "auth.phone_changed"
	PhoneRemoved      Event = "auth.phone_removed"
	PasskeyAdded      Event = "auth.passkey_added"
	PasskeyRemoved    Event = "auth.passkey_removed"
	TwoStepOn         Event = "auth.two_step_on"
	TwoStepOff        Event = "auth.two_step_off"
	NewSignIn         Event = "security.new_sign_in"
	SessionReused     Event = "security.session_reused"
	// SupportViewed tells a person that someone viewed the application as them.
	SupportViewed Event = "security.support_viewed"
	// What administrators change.
	AccountDisabled     Event = "security.account_disabled"
	AccountEnabled      Event = "security.account_enabled"
	PlatformRoleChanged Event = "security.platform_role_changed"
	// PlatformPermissionsChanged tells the holders of a platform role that what it may do was edited.
	PlatformPermissionsChanged Event = "security.platform_permissions_changed"
	SecondStepRemoved          Event = "security.two_step_removed"
	RecoveryStarted            Event = "security.recovery_started"
	AccountRecovery            Event = "account.recovery"
	TeamAdministered           Event = "admin.team_changed"

	TeamInvitation         Event = "team.invitation"
	TeamInvitationReceived Event = "team.invitation_received"
	TeamInvitationAccepted Event = "team.invitation_accepted"
	TeamAdded              Event = "team.member_added"
	TeamRemoved            Event = "team.member_removed"
	TeamSuspended          Event = "team.member_suspended"
	TeamReactivated        Event = "team.member_reactivated"
	TeamRoleChanged        Event = "team.role_changed"
	TeamPermissionsChanged Event = "team.permissions_changed"
	TeamOwnership          Event = "team.ownership"
)

// Category groups events, so that people choose about kinds of news rather than about each one.
type Category string

const (
	// Account messages are the ones joining and recovery cannot do without. Nobody chooses about them.
	AccountMessages    Category = "account"
	SecurityAlerts     Category = "security"
	TeamNews           Category = "team"
	AdministrationNews Category = "administration"
)

// CategoryInfo describes a category to people.
type CategoryInfo struct {
	Key                Category
	Label, Description string
}

// Categories are listed in the order screens show them.
var Categories = []CategoryInfo{
	{SecurityAlerts, "Security alerts", "Sign-ins from a new device and changes to how you sign in."},
	{TeamNews, "Teams", "Invitations, and changes to your place in a team."},
	{AdministrationNews, "Administration", "What the platform's administrators change about your teams."},
}

// Wording is what a message says on one channel. Subject is an email's subject or a notification's title; a text
// message has none. Placeholders are written {{.Name}}.
type Wording struct{ Subject, Body string }

// Definition says what an event is, what its wording may use and how it reads unless an administrator says otherwise.
type Definition struct {
	Event    Event
	Category Category
	// Name describes the event to administrators.
	Name string
	// Variables are what the wording may use, each with an example. "App", the installation's name, is always one.
	Variables map[string]string
	// Keep are the variables the wording sent outside the application cannot leave out, such as the link.
	Keep []string
	// Wordings hold the built-in wording for each channel the event uses.
	Wordings map[Channel]Wording
}

// Channels lists the event's channels in a fixed order, the application first.
func (d Definition) Channels() []Channel {
	var out []Channel
	for _, c := range []Channel{InApp, Email, SMS} {
		if _, ok := d.Wordings[c]; ok {
			out = append(out, c)
		}
	}
	return out
}

const (
	exampleName  = "Sam Taylor"
	exampleReset = "https://app.example.com/forgot-password"
	exampleLink  = "https://app.example.com/teams/acme"
	exampleTeam  = "Acme"
	exampleRole  = "Member"
)

// vars is the variables most messages to a person have, and any more.
func vars(more ...string) map[string]string {
	out := map[string]string{}
	for i := 0; i+1 < len(more); i += 2 {
		out[more[i]] = more[i+1]
	}
	return out
}

func personal(more ...string) map[string]string {
	return vars(append([]string{"Name", exampleName, "Reset", exampleReset}, more...)...)
}

func team(more ...string) map[string]string {
	return vars(append([]string{"Name", exampleName, "Team", exampleTeam, "Link", exampleLink}, more...)...)
}

// definitions is every event. Adding one here gives it wording, a template administrators can edit and, by its
// category, the choices people make about it.
var definitions = []Definition{
	{Event: Welcome, Category: AccountMessages, Name: "Welcome to a new account", Variables: vars("Name", exampleName),
		Wordings: map[Channel]Wording{
			InApp: {"Welcome to {{.App}}", "Your account is ready. Complete your profile when you have a moment."},
		}},
	{Event: VerifyRegistration, Category: AccountMessages, Name: "Confirm a new account",
		Variables: vars("Name", exampleName, "Link", "https://app.example.com/verify-email#token=example"), Keep: []string{"Link"},
		Wordings: map[Channel]Wording{Email: {"Confirm your email for {{.App}}", `Hello {{.Name}},

Confirm your email address to finish creating your account:

{{.Link}}

You will be asked for the password you chose. The link works once, for 24 hours.

If you did not create an account, ignore this message. Nothing happens without the password.`}}},
	{Event: ConfirmEmail, Category: AccountMessages, Name: "Confirm an email address",
		Variables: vars("Name", exampleName, "Link", "https://app.example.com/verify-email#token=example"), Keep: []string{"Link"},
		Wordings: map[Channel]Wording{Email: {"Confirm your email for {{.App}}", `Hello {{.Name}},

Confirm that this address is yours. Sign in first, then open:

{{.Link}}

The link works once, for 24 hours. If you did not expect it, ignore this message.`}}},
	{Event: ResetPassword, Category: AccountMessages, Name: "Reset a password",
		Variables: vars("Name", exampleName, "Link", "https://app.example.com/reset-password#token=example"), Keep: []string{"Link"},
		Wordings: map[Channel]Wording{Email: {"Choose a new password for {{.App}}", `Hello {{.Name}},

Choose a new password here:

{{.Link}}

The link works once, for an hour. If you did not ask for it, ignore this message: your password is unchanged.`}}},
	{Event: AccountExists, Category: AccountMessages, Name: "Registration with an address that has an account",
		Variables: vars("SignIn", "https://app.example.com/sign-in", "Reset", exampleReset),
		Wordings: map[Channel]Wording{Email: {"You already have an account at {{.App}}", `Hello,

Someone, perhaps you, tried to create an account with this email address. There is one already.

Sign in: {{.SignIn}}
Forgot your password? {{.Reset}}

If this was not you, there is nothing you need to do.`}}},
	{Event: AccountInvitation, Category: AccountMessages, Name: "Invitation to the application",
		Variables: vars("Name", exampleName, "Inviter", "Priya Menon", "Role", "User", "Days", "7",
			"Link", "https://app.example.com/accept-invitation#token=example"),
		Keep: []string{"Link"},
		Wordings: map[Channel]Wording{Email: {"{{.Inviter}} invited you to {{.App}}", `Hello {{.Name}},

{{.Inviter}} made an account for you at {{.App}}, as {{.Role}}.

Choose your password here:

{{.Link}}

The link works once, for {{.Days}} days. If you did not expect it, ignore this message.`}}},
	{Event: SignInCode, Category: AccountMessages, Name: "Code for a mobile number",
		Variables: vars("Code", "123456", "Minutes", "5"), Keep: []string{"Code"},
		Wordings: map[Channel]Wording{SMS: {"", `{{.Code}} is your {{.App}} code. It works for {{.Minutes}} minutes. Do not share it.`}}},

	{Event: SupportViewed, Category: SecurityAlerts, Name: "Account viewed by an administrator",
		Variables: personal("Viewer", "Sam Taylor", "Reason", "Helping with an invoice"),
		Wordings: map[Channel]Wording{
			InApp: {"{{.Viewer}} viewed your account", "{{.Viewer}} could see your account for up to 30 minutes, and could change nothing. Reason: {{.Reason}}"},
			Email: {"An administrator viewed your {{.App}} account", `Hello {{.Name}},

{{.Viewer}} began viewing your account to help. For up to 30 minutes they can see what you see, and change nothing.

Reason: {{.Reason}}

If you did not expect this, contact your administrator.`},
		}},
	{Event: PasswordChanged, Category: SecurityAlerts, Name: "Password changed",
		Variables: personal("Devices", "your other devices were"),
		Wordings: map[Channel]Wording{
			InApp: {"Your password was changed", "Your password was changed and {{.Devices}} signed out."},
			Email: {"Your {{.App}} password was changed", `Hello {{.Name}},

Your password was changed and {{.Devices}} signed out.

If you did not do this, choose a new password now: {{.Reset}}`},
			SMS: {"", `Your {{.App}} password was changed. If this was not you, reset it now.`},
		}},
	{Event: IdentityConnected, Category: SecurityAlerts, Name: "Sign-in provider connected", Variables: personal("Provider", "Google"),
		Wordings: map[Channel]Wording{
			InApp: {"{{.Provider}} was connected", "You can now sign in to your account with {{.Provider}}."},
			Email: {"{{.Provider}} was connected to your {{.App}} account", `Hello {{.Name}},

You can now sign in to your account with {{.Provider}}.

If you did not do this, choose a new password now and tell your administrator: {{.Reset}}`},
		}},
	{Event: IdentityRemoved, Category: SecurityAlerts, Name: "Sign-in provider disconnected", Variables: personal("Provider", "Google"),
		Wordings: map[Channel]Wording{
			InApp: {"{{.Provider}} was disconnected", "You can no longer sign in to your account with {{.Provider}}."},
			Email: {"{{.Provider}} was disconnected from your {{.App}} account", `Hello {{.Name}},

You can no longer sign in to your account with {{.Provider}}.

If you did not do this, choose a new password now: {{.Reset}}`},
		}},
	{Event: EmailChanged, Category: SecurityAlerts, Name: "Email address changed", Variables: personal("New", "sam@example.org"),
		Wordings: map[Channel]Wording{
			InApp: {"Your email address was changed", "Your account now uses {{.New}}."},
			Email: {"The email address of your {{.App}} account was changed", `Hello {{.Name}},

Your account now uses {{.New}}. This is the last message sent to this address.

If you did not do this, tell your administrator at once.`},
		}},
	{Event: PhoneChanged, Category: SecurityAlerts, Name: "Mobile number changed", Variables: personal("Number", "+919000000000"),
		Wordings: map[Channel]Wording{
			InApp: {"Your mobile number was changed", "Your account now uses the number {{.Number}}."},
			Email: {"The mobile number of your {{.App}} account was changed", `Hello {{.Name}},

Your account now uses the number {{.Number}}.

If you did not do this, choose a new password now: {{.Reset}}`},
		}},
	{Event: PhoneRemoved, Category: SecurityAlerts, Name: "Mobile number removed", Variables: personal(),
		Wordings: map[Channel]Wording{
			InApp: {"Your mobile number was removed", "Your account no longer signs in with a mobile number."},
			Email: {"The mobile number was removed from your {{.App}} account", `Hello {{.Name}},

Your account no longer signs in with a mobile number.

If you did not do this, choose a new password now: {{.Reset}}`},
		}},
	{Event: PasskeyAdded, Category: SecurityAlerts, Name: "Passkey added", Variables: personal("Passkey", "Work laptop"),
		Wordings: map[Channel]Wording{
			InApp: {"A passkey was added", "“{{.Passkey}}” can now sign in to your account."},
			Email: {"A passkey was added to your {{.App}} account", `Hello {{.Name}},

The passkey “{{.Passkey}}” can now sign in to your account.

If you did not do this, remove it and choose a new password now: {{.Reset}}`},
		}},
	{Event: PasskeyRemoved, Category: SecurityAlerts, Name: "Passkey removed", Variables: personal("Passkey", "Work laptop"),
		Wordings: map[Channel]Wording{
			InApp: {"A passkey was removed", "“{{.Passkey}}” can no longer sign in to your account."},
			Email: {"A passkey was removed from your {{.App}} account", `Hello {{.Name}},

The passkey “{{.Passkey}}” can no longer sign in to your account.

If you did not do this, choose a new password now: {{.Reset}}`},
		}},
	{Event: TwoStepOn, Category: SecurityAlerts, Name: "Two-step verification turned on", Variables: personal(),
		Wordings: map[Channel]Wording{
			InApp: {"Two-step verification is on", "From now on signing in asks for a code from your authenticator app."},
			Email: {"Two-step verification is on for your {{.App}} account", `Hello {{.Name}},

From now on signing in asks for a code from your authenticator app. Keep your recovery codes somewhere safe.

If you did not do this, choose a new password now and tell your administrator: {{.Reset}}`},
		}},
	{Event: TwoStepOff, Category: SecurityAlerts, Name: "Two-step verification turned off", Variables: personal(),
		Wordings: map[Channel]Wording{
			InApp: {"Two-step verification was turned off", "Signing in no longer asks for a second code."},
			Email: {"Two-step verification was turned off for your {{.App}} account", `Hello {{.Name}},

Signing in no longer asks for a second code.

If you did not do this, choose a new password now and turn it on again: {{.Reset}}`},
			SMS: {"", `Two-step verification was turned off for your {{.App}} account. If this was not you, change your password now.`},
		}},
	{Event: NewSignIn, Category: SecurityAlerts, Name: "Sign-in from a new device",
		Variables: personal("Device", "Chrome on macOS", "Address", "198.51.100.7", "Time", "28 Nov 2026, 09:30 UTC"),
		Wordings: map[Channel]Wording{
			InApp: {"New sign-in to your account", "{{.Device}}, from {{.Address}}."},
			Email: {"New sign-in to your {{.App}} account", `Hello {{.Name}},

Your account was signed in to with {{.Device}}, from the address {{.Address}}, on {{.Time}}.

If this was you, there is nothing to do. If not, choose a new password now: {{.Reset}}`},
			SMS: {"", `New sign-in to your {{.App}} account with {{.Device}}. Not you? Change your password now.`},
		}},
	{Event: SessionReused, Category: SecurityAlerts, Name: "Session ended as a copy of it was used", Variables: personal(),
		Wordings: map[Channel]Wording{
			InApp: {"A sign-in was ended for your safety", "The key of one of your sign-ins was used twice, which can mean it was copied."},
			Email: {"A sign-in to your {{.App}} account was ended", `Hello {{.Name}},

One of your sign-ins was ended because its key was used twice, which can mean someone copied it.

Sign in again. If anything looks unfamiliar, choose a new password: {{.Reset}}`},
		}},

	{Event: AccountDisabled, Category: SecurityAlerts, Name: "Account suspended or deactivated",
		Variables: personal("Change", "suspended"),
		Wordings: map[Channel]Wording{
			InApp: {"Your account was {{.Change}}", "An administrator {{.Change}} your account."},
			Email: {"Your {{.App}} account was {{.Change}}", `Hello {{.Name}},

An administrator {{.Change}} your account. You cannot sign in until it is activated again.

If you think this is a mistake, write to your administrator.`},
		}},
	{Event: AccountEnabled, Category: SecurityAlerts, Name: "Account activated again", Variables: personal(),
		Wordings: map[Channel]Wording{
			InApp: {"Your account was activated again", "You can use it as before."},
			Email: {"Your {{.App}} account is active again", `Hello {{.Name}},

An administrator activated your account again. You can sign in.`},
		}},
	{Event: PlatformRoleChanged, Category: SecurityAlerts, Name: "Platform role changed",
		Variables: personal("Role", "Administrator"),
		Wordings: map[Channel]Wording{
			InApp: {"Your role changed", "You are now {{.Role}}."},
			Email: {"Your role at {{.App}} changed", `Hello {{.Name}},

An administrator changed your role to {{.Role}}.

If you did not expect this, write to your administrator.`},
		}},
	{Event: PlatformPermissionsChanged, Category: SecurityAlerts, Name: "What a platform role may do changed",
		Variables: personal("Role", "Manager"),
		Wordings: map[Channel]Wording{
			InApp: {"What {{.Role}} may do changed", "An administrator edited your role."},
		}},
	{Event: SecondStepRemoved, Category: SecurityAlerts, Name: "An administrator turned off two-step verification",
		Variables: personal(),
		Wordings: map[Channel]Wording{
			InApp: {"Two-step verification was turned off", "An administrator turned it off and signed you out. Turn it on again under Security."},
			Email: {"Two-step verification was turned off for your {{.App}} account", `Hello {{.Name}},

An administrator turned off two-step verification for your account and signed you out everywhere. Sign in and turn it on again.

If you did not ask for this, choose a new password now and tell your administrator: {{.Reset}}`},
		}},
	{Event: RecoveryStarted, Category: SecurityAlerts, Name: "An administrator started recovering an account",
		Variables: personal("New", "sam@example.org"),
		Wordings: map[Channel]Wording{
			InApp: {"Your account is being recovered", "An administrator sent a link to {{.New}} to move your account there."},
			Email: {"Your {{.App}} account is being moved to another address", `Hello {{.Name}},

An administrator sent a link to {{.New}}. Whoever follows it moves your account to that address and chooses a new password.

If you did not ask for this, sign in now, which cancels the link, and tell your administrator.`},
		}},
	{Event: AccountRecovery, Category: AccountMessages, Name: "Get back into an account",
		Variables: vars("Name", exampleName, "Link", "https://app.example.com/verify-email#token=example"), Keep: []string{"Link"},
		Wordings: map[Channel]Wording{
			Email: {"Get back into your {{.App}} account", `Hello {{.Name}},

An administrator is helping you get back into your account. Open this link to use this address from now on and choose a new password:

{{.Link}}

The link works once, for 24 hours. If you did not ask for it, do nothing.`},
		}},
	{Event: TeamAdministered, Category: AdministrationNews, Name: "An administrator changed your team",
		Variables: team("Change", "was archived"),
		Wordings: map[Channel]Wording{
			InApp: {"An administrator changed {{.Team}}", "The team {{.Change}}."},
			Email: {"An administrator changed {{.Team}}", `Hello {{.Name}},

An administrator of {{.App}} changed the team {{.Team}}: it {{.Change}}.`},
		}},

	// Sent to an address, which may have no account, so nobody chooses about it.
	{Event: TeamInvitation, Category: AccountMessages, Name: "Invitation to a team, by email",
		Variables: vars("Inviter", exampleName, "Team", exampleTeam, "Role", exampleRole, "Days", "7",
			"Link", "https://app.example.com/team-invitation#token=example"),
		Keep: []string{"Link"},
		Wordings: map[Channel]Wording{Email: {"{{.Inviter}} invited you to {{.Team}} on {{.App}}", `Hello,

{{.Inviter}} invites you to join the team {{.Team}} as {{.Role}}.

Accept or decline here:

{{.Link}}

The invitation works once, for {{.Days}} days. If you did not expect it, ignore this message.`}}},
	{Event: TeamInvitationReceived, Category: TeamNews, Name: "Invitation to a team, for someone with an account",
		Variables: vars("Name", exampleName, "Inviter", "Alex Foster", "Team", exampleTeam, "Role", exampleRole),
		Wordings: map[Channel]Wording{
			InApp: {"{{.Inviter}} invited you to {{.Team}}", "As {{.Role}}. Accept or decline it under your teams."},
		}},
	{Event: TeamInvitationAccepted, Category: TeamNews, Name: "Your invitation was accepted", Variables: team("Member", "Nia Park"),
		Wordings: map[Channel]Wording{
			InApp: {"{{.Member}} joined {{.Team}}", "They accepted your invitation."},
			Email: {"{{.Member}} joined {{.Team}}", `Hello {{.Name}},

{{.Member}} accepted your invitation and is now in {{.Team}}:

{{.Link}}`},
		}},
	{Event: TeamAdded, Category: TeamNews, Name: "Added to a team", Variables: team("Role", exampleRole),
		Wordings: map[Channel]Wording{
			InApp: {"You were added to {{.Team}}", "As {{.Role}}."},
			Email: {"You were added to {{.Team}} on {{.App}}", `Hello {{.Name}},

You are now in the team {{.Team}} as {{.Role}}:

{{.Link}}

You can leave the team from its page.`},
			SMS: {"", `You were added to the team {{.Team}} on {{.App}} as {{.Role}}.`},
		}},
	{Event: TeamRemoved, Category: TeamNews, Name: "Removed from a team", Variables: team(),
		Wordings: map[Channel]Wording{
			InApp: {"You were removed from {{.Team}}", "Your account is unchanged."},
			Email: {"You were removed from {{.Team}} on {{.App}}", `Hello {{.Name}},

You are no longer in the team {{.Team}}. Your account is unchanged.`},
		}},
	{Event: TeamSuspended, Category: TeamNews, Name: "Suspended from a team", Variables: team(),
		Wordings: map[Channel]Wording{
			InApp: {"You were suspended from {{.Team}}", "You cannot use the team until someone who manages it lets you back."},
			Email: {"Your access to {{.Team}} is suspended", `Hello {{.Name}},

You cannot use the team {{.Team}} until someone who manages it lets you back. Your account is unchanged.`},
		}},
	{Event: TeamReactivated, Category: TeamNews, Name: "Let back into a team", Variables: team(),
		Wordings: map[Channel]Wording{
			InApp: {"Your access to {{.Team}} is back", "You can use the team again."},
			Email: {"Your access to {{.Team}} is back", `Hello {{.Name}},

You can use the team {{.Team}} again:

{{.Link}}`},
		}},
	{Event: TeamRoleChanged, Category: TeamNews, Name: "Role in a team changed", Variables: team("Role", "Team Admin"),
		Wordings: map[Channel]Wording{
			InApp: {"Your role in {{.Team}} changed", "You are now {{.Role}}."},
			Email: {"Your role in {{.Team}} changed", `Hello {{.Name}},

Your role in the team {{.Team}} is now {{.Role}}:

{{.Link}}`},
		}},
	{Event: TeamPermissionsChanged, Category: TeamNews, Name: "What a role may do changed", Variables: team("Role", "Reviewer"),
		Wordings: map[Channel]Wording{
			InApp: {"What {{.Role}} may do changed", "Your role in {{.Team}} was edited."},
		}},
	{Event: TeamOwnership, Category: TeamNews, Name: "A team was handed to you", Variables: team(),
		Wordings: map[Channel]Wording{
			InApp: {"{{.Team}} is now yours", "You are its owner."},
			Email: {"{{.Team}} is now yours", `Hello {{.Name}},

You are now the owner of the team {{.Team}}:

{{.Link}}`},
		}},
}

var byEvent = func() map[Event]Definition {
	out := make(map[Event]Definition, len(definitions))
	for _, d := range definitions {
		out[d.Event] = d
	}
	return out
}()

// Definitions returns every event, in the order of categories and then as listed.
func Definitions() []Definition {
	order := map[Category]int{AccountMessages: 0}
	for i, c := range Categories {
		order[c.Key] = i + 1
	}
	out := slices.Clone(definitions)
	slices.SortStableFunc(out, func(a, b Definition) int { return cmp.Compare(order[a.Category], order[b.Category]) })
	return out
}

// Add takes in what a module has to tell people: a kind of news, listed before the one named, its events, and their
// built-in wording in Hindi. A module calls it from an init function, so that it is done before anything asks.
func Add(news CategoryInfo, before Category, more []Definition, inHindi map[Event]map[Channel]Wording) {
	at := slices.IndexFunc(Categories, func(c CategoryInfo) bool { return c.Key == before })
	if at < 0 {
		at = len(Categories)
	}
	Categories = slices.Insert(Categories, at, news)
	definitions = append(definitions, more...)
	for _, d := range more {
		byEvent[d.Event] = d
	}
	maps.Copy(hindi, inHindi)
}

// Vars is the variables of a message, by name and example; TeamVars those most messages about a team have, and more.
func Vars(more ...string) map[string]string { return vars(more...) }

// TeamVars is the variables most messages about a team have, and any more.
func TeamVars(more ...string) map[string]string { return team(more...) }

// DefinitionOf returns what is known of an event.
func DefinitionOf(event Event) (Definition, bool) {
	d, ok := byEvent[event]
	return d, ok
}
