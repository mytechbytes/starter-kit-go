package app_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/fxamacker/cbor/v2"
	"github.com/google/uuid"
)

// What an authenticator says it did, as the standard writes it.
const (
	userPresent  = 0x01
	userVerified = 0x04
	backedUp     = 0x08 | 0x10 // may be, and is
	attested     = 0x40
)

var b64 = base64.RawURLEncoding

// device stands in for a person's phone or security key: it makes passkeys and answers with them.
type device struct {
	t      *testing.T
	origin string
	id     []byte
	key    *ecdsa.PrivateKey
	handle []byte
	count  uint32
	// flags are what it claims; verified and present unless a test says otherwise.
	flags byte
}

func newDevice(t *testing.T, origin string) *device {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 32)
	_, _ = rand.Read(id)
	return &device{t: t, origin: origin, id: id, key: key, flags: userPresent | userVerified}
}

type ceremonyView struct {
	Ceremony string
	Options  struct {
		PublicKey struct {
			Challenge        string
			RPID             string `json:"rpId"`
			RP               struct{ ID string }
			User             struct{ ID, Name string }
			UserVerification string
			AllowCredentials []struct{ ID string }
			Excluded         []struct{ ID string }                          `json:"excludeCredentials"`
			Selection        struct{ ResidentKey, UserVerification string } `json:"authenticatorSelection"`
		}
	}
}

func (d *device) clientData(kind, challenge string) []byte {
	data, err := json.Marshal(object{"type": kind, "challenge": challenge, "origin": d.origin, "crossOrigin": false})
	if err != nil {
		d.t.Fatal(err)
	}
	return data
}

func (d *device) authData(rp string, flags byte) []byte {
	hash := sha256.Sum256([]byte(rp))
	out := append(hash[:], flags)
	return binary.BigEndian.AppendUint32(out, d.count)
}

// make answers a question for a new passkey.
func (d *device) make(q ceremonyView) object {
	d.t.Helper()
	asked := q.Options.PublicKey
	handle, err := b64.DecodeString(asked.User.ID)
	if err != nil {
		d.t.Fatal(err)
	}
	d.handle = handle
	point, err := d.key.PublicKey.Bytes()
	if err != nil {
		d.t.Fatal(err)
	}
	// An elliptic-curve key as COSE writes one.
	public, err := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: point[1:33], -3: point[33:]})
	if err != nil {
		d.t.Fatal(err)
	}
	data := d.authData(asked.RP.ID, d.flags|attested)
	data = append(data, make([]byte, 16)...)
	data = binary.BigEndian.AppendUint16(data, uint16(len(d.id)))
	data = append(append(data, d.id...), public...)
	attestation, err := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": data})
	if err != nil {
		d.t.Fatal(err)
	}
	return object{
		"id": b64.EncodeToString(d.id), "rawId": b64.EncodeToString(d.id), "type": "public-key", "clientExtensionResults": object{},
		"response": object{
			"clientDataJSON":    b64.EncodeToString(d.clientData("webauthn.create", asked.Challenge)),
			"attestationObject": b64.EncodeToString(attestation), "transports": []string{"internal"},
		},
	}
}

// answer signs a question with the passkey.
func (d *device) answer(q ceremonyView) object {
	d.t.Helper()
	asked := q.Options.PublicKey
	d.count++
	data := d.authData(asked.RPID, d.flags)
	client := d.clientData("webauthn.get", asked.Challenge)
	clientHash := sha256.Sum256(client)
	signed := sha256.Sum256(append(append([]byte{}, data...), clientHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, d.key, signed[:])
	if err != nil {
		d.t.Fatal(err)
	}
	return object{
		"id": b64.EncodeToString(d.id), "rawId": b64.EncodeToString(d.id), "type": "public-key", "clientExtensionResults": object{},
		"response": object{
			"clientDataJSON": b64.EncodeToString(client), "authenticatorData": b64.EncodeToString(data),
			"signature": b64.EncodeToString(signature), "userHandle": b64.EncodeToString(d.handle),
		},
	}
}

// onLocalhost is the application reached by a host name, as passkeys require.
func onLocalhost(t *testing.T) acme {
	t.Helper()
	named := func(address string) string { return strings.Replace(address, "127.0.0.1", "localhost", 1) }
	a := withAcmeOn(t, func(w *world, address string) { w.infra.Config.AppOrigin = named(address) })
	a.url = named(a.url)
	return a
}

func (d *device) ready(a acme) *device { d.origin = a.url; return d }

func (b *browser) question(path string, body any) ceremonyView {
	b.t.Helper()
	var q ceremonyView
	b.want(200, b.post(path, body)).into(b.t, &q)
	return q
}

type passkeyList struct {
	Available bool
	Items     []struct {
		ID         uuid.UUID
		Name       string
		Synced     bool
		LastUsedAt *string
	}
}

func (b *browser) passkeys() passkeyList {
	b.t.Helper()
	var v passkeyList
	b.want(200, b.get("/api/v1/security/passkeys")).into(b.t, &v)
	return v
}

func (b *browser) addPasskey(d *device, name string) {
	b.t.Helper()
	q := b.question("/api/v1/security/passkeys/options", object{"currentPassword": password})
	b.want(204, b.post("/api/v1/security/passkeys", object{"ceremony": q.Ceremony, "name": name, "credential": d.make(q)}))
}

func (b *browser) passkeySignIn(d *device) reply {
	b.t.Helper()
	q := b.question("/api/v1/auth/passkey/options", nil)
	return b.post("/api/v1/auth/passkey", object{"ceremony": q.Ceremony, "credential": d.answer(q)})
}

func TestAddingPasskeys(t *testing.T) {
	a := onLocalhost(t)
	member, owner := a.signedInAs(t, "member@example.com"), a.signedInAs(t, "owner@example.com")
	if v := member.passkeys(); !v.Available || len(v.Items) != 0 {
		t.Fatalf("%+v", v)
	}
	const options, add = "/api/v1/security/passkeys/options", "/api/v1/security/passkeys"
	refusedWith(t, member.post(options, object{"currentPassword": "wrong"}), 422, "currentPassword", "")
	visitor := a.browser(t)
	visitor.want(401, visitor.post(options, object{"currentPassword": password}))

	phone := newDevice(t, a.url)
	q := member.question(options, object{"currentPassword": password})
	asked := q.Options.PublicKey
	host, _ := url.Parse(a.url)
	if asked.RP.ID != host.Hostname() || asked.User.Name != "member@example.com" || asked.Selection.UserVerification != "required" ||
		asked.Selection.ResidentKey != "required" {
		t.Errorf("asked %+v", asked)
	}
	// The handle kept on the device says nothing about the person.
	if handle, _ := b64.DecodeString(asked.User.ID); len(handle) != 16 {
		t.Errorf("handle %q", asked.User.ID)
	}
	// A question is answered by whoever asked it.
	made := phone.make(q)
	refusedWith(t, owner.post(add, object{"ceremony": q.Ceremony, "name": "Mine", "credential": made}), 410, "", "too long")
	// And once.
	member.want(410, member.post(add, object{"ceremony": q.Ceremony, "name": "Mine", "credential": made}))

	for name, spoil := range map[string]func(*device){
		"a device that did not make sure of its user": func(d *device) { d.flags = userPresent },
		"an answer given on another site":             func(d *device) { d.origin = "https://evil.example" },
	} {
		bad := newDevice(t, a.url)
		spoil(bad)
		q := member.question(options, object{"currentPassword": password})
		if r := member.post(add, object{"ceremony": q.Ceremony, "name": "x", "credential": bad.make(q)}); r.status != 400 {
			t.Errorf("%s: %d %s", name, r.status, r.raw)
		}
	}
	// An answer to another question.
	first, second := member.question(options, object{"currentPassword": password}), member.question(options, object{"currentPassword": password})
	member.want(400, member.post(add, object{"ceremony": second.Ceremony, "name": "x", "credential": newDevice(t, a.url).make(first)}))
	refusedWith(t, member.post(add, object{"ceremony": "x", "name": " ", "credential": made}), 422, "name", "")

	a.sent(t)
	member.addPasskey(phone, "  My\nphone ")
	list := member.passkeys()
	if len(list.Items) != 1 || list.Items[0].Name != "My phone" || list.Items[0].Synced || list.Items[0].LastUsedAt != nil {
		t.Fatalf("%+v", list)
	}
	if m := a.only(t); !strings.Contains(m.Subject, "passkey was added") || !strings.Contains(m.Text, "My phone") {
		t.Errorf("%+v", m)
	}
	// A device that holds one of theirs is told so; and no passkey is two accounts'.
	if again := member.question(options, object{"currentPassword": password}); len(again.Options.PublicKey.Excluded) != 1 {
		t.Errorf("%+v", again.Options.PublicKey)
	}
	q = owner.question(options, object{"currentPassword": password})
	refusedWith(t, owner.post(add, object{"ceremony": q.Ceremony, "name": "Taken", "credential": phone.make(q)}), 409, "", "already")

	for i := range 9 {
		d := newDevice(t, a.url)
		if i == 0 {
			d.flags |= backedUp
		}
		member.addPasskey(d, "Another")
	}
	if !member.passkeys().Items[1].Synced {
		t.Error("a synced passkey is not said to be")
	}
	refusedWith(t, member.post(options, object{"currentPassword": password}), 409, "", "as many passkeys")
	// Another's are not theirs to remove.
	owner.want(404, owner.remove(add+"/"+list.Items[0].ID.String(), object{"currentPassword": password}))
	refusedWith(t, member.remove(add+"/"+list.Items[0].ID.String(), object{"currentPassword": "no"}), 422, "currentPassword", "")
	member.want(204, member.remove(add+"/"+list.Items[0].ID.String(), object{"currentPassword": password}))
	if n := len(member.passkeys().Items); n != 9 {
		t.Errorf("%d left", n)
	}
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action IN ('passkey.added', 'passkey.removed')`); n != 11 {
		t.Errorf("%d records", n)
	}
}

func TestSigningInWithAPasskey(t *testing.T) {
	a := onLocalhost(t)
	setup := a.signedInAs(t, "member@example.com")
	phone := newDevice(t, a.url)
	setup.addPasskey(phone, "Phone")
	// Two-step verification does not ask for a code besides: the device has already made sure of its user.
	setup.turnOn()

	b := a.browser(t)
	q := b.question("/api/v1/auth/passkey/options", nil)
	if q.Options.PublicKey.UserVerification != "required" || len(q.Options.PublicKey.AllowCredentials) != 0 {
		t.Errorf("%+v", q.Options.PublicKey)
	}
	answer := phone.answer(q)
	r := b.want(200, b.post("/api/v1/auth/passkey", object{"ceremony": q.Ceremony, "credential": answer}))
	if r.body.Status != "signed_in" || r.body.Session == nil || !b.signedIn() {
		t.Fatalf("%s", r.raw)
	}
	if n := a.count(t, `SELECT count(*) FROM user_sessions WHERE auth_method = 'passkey' AND mfa_verified_at IS NOT NULL`); n != 1 {
		t.Errorf("%d sessions", n)
	}
	if b.passkeys().Items[0].LastUsedAt == nil {
		t.Error("its use is not noted")
	}
	// An answer works once.
	thief := a.browser(t)
	thief.want(410, thief.post("/api/v1/auth/passkey", object{"ceremony": q.Ceremony, "credential": answer}))
	next := thief.question("/api/v1/auth/passkey/options", nil)
	thief.want(401, thief.post("/api/v1/auth/passkey", object{"ceremony": next.Ceremony, "credential": answer}))

	for name, spoil := range map[string]func(*device){
		"not verified":      func(d *device) { d.flags = userPresent },
		"another site":      func(d *device) { d.origin = "https://evil.example" },
		"another key":       func(d *device) { d.key = newDevice(t, a.url).key },
		"an unknown one":    func(d *device) { d.id = []byte("unknown-credential") },
		"an unknown person": func(d *device) { id := uuid.New(); d.handle = id[:] },
		"no person":         func(d *device) { d.handle = []byte("x") },
		"someone else": func(d *device) {
			id := a.user(t, "owner@example.com")
			d.handle = id[:]
		},
	} {
		bad := *phone
		spoil(&bad)
		other := a.browser(t)
		if r := other.passkeySignIn(&bad); r.status != 401 || other.signedIn() {
			t.Errorf("%s: %d %s", name, r.status, r.raw)
		}
		phone.count = bad.count
	}
	if n := a.count(t, `SELECT count(*) FROM login_history WHERE method = 'passkey' AND NOT success AND user_id = $1`, a.user(t, "member@example.com")); n < 3 {
		t.Errorf("%d failures recorded against the account", n)
	}
	b2 := a.browser(t)
	b2.want(200, b2.passkeySignIn(phone))

	// One that counts backwards may be a copy.
	copyOf := *phone
	copyOf.count = 0
	refusedWith(t, a.browser(t).passkeySignIn(&copyOf), 401, "", "may have been copied")
	if n := a.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'passkey.refused_as_copied'`); n != 1 {
		t.Errorf("%d", n)
	}

	id := a.user(t, "member@example.com")
	a.exec(t, `UPDATE users SET status = 'suspended' WHERE id = $1`, id)
	refused := a.browser(t)
	refusedWith(t, refused.passkeySignIn(phone), 403, "", "disabled")
	a.exec(t, `UPDATE users SET status = 'active' WHERE id = $1`, id)

	root := a.signedInAs(t, "superadmin@example.com")
	root.switchFeature("passkey_sign_in", false)
	off := a.browser(t)
	off.want(403, off.post("/api/v1/auth/passkey/options", nil))
	if got := off.get("/api/v1/auth/config"); !strings.Contains(got.raw, `"passkeys":false`) {
		t.Errorf("%s", got.raw)
	}
	root.switchFeature("passkey_sign_in", true)
	// Removed, it opens nothing.
	last := a.browser(t)
	last.want(200, last.passkeySignIn(phone))
	last.want(204, last.remove("/api/v1/security/passkeys/"+last.passkeys().Items[0].ID.String(), object{"currentPassword": password}))
	gone := a.browser(t)
	gone.want(401, gone.passkeySignIn(phone))
}

func TestAPasskeyAsTheSecondStep(t *testing.T) {
	a := onLocalhost(t)
	member, owner := a.signedInAs(t, "member@example.com"), a.signedInAs(t, "owner@example.com")
	phone, theirs := newDevice(t, a.url), newDevice(t, a.url)
	member.addPasskey(phone, "Phone")
	owner.addPasskey(theirs, "Theirs")
	member.turnOn()

	b := a.browser(t)
	const options, finish = "/api/v1/auth/mfa/passkey/options", "/api/v1/auth/mfa/passkey"
	b.want(410, b.post(options, nil))
	if r := b.want(200, b.signIn("member@example.com", password)); r.body.Status != "mfa_required" {
		t.Fatalf("%s", r.raw)
	}
	if r := b.want(200, b.get("/api/v1/auth/mfa")); !strings.Contains(r.raw, `"passkey":true`) {
		t.Errorf("%s", r.raw)
	}
	q := b.question(options, nil)
	if len(q.Options.PublicKey.AllowCredentials) != 1 {
		t.Errorf("%+v", q.Options.PublicKey)
	}
	// Someone else's passkey does not pass.
	b.want(401, b.post(finish, object{"ceremony": q.Ceremony, "credential": theirs.answer(q)}))
	// Nor an answer to a question asked at the sign-in page.
	front := b.question("/api/v1/auth/passkey/options", nil)
	b.want(410, b.post(finish, object{"ceremony": front.Ceremony, "credential": phone.answer(front)}))
	q = b.question(options, nil)
	answer := phone.answer(q)
	// The answer alone, without the first step, signs nobody in.
	stranger := a.browser(t)
	stranger.want(410, stranger.post(finish, object{"ceremony": q.Ceremony, "credential": answer}))
	if r := b.want(200, b.post(finish, object{"ceremony": q.Ceremony, "credential": answer})); r.body.Status != "signed_in" || !b.signedIn() {
		t.Fatalf("%s", r.raw)
	}
	b.want(410, b.get("/api/v1/auth/mfa"))
	if n := a.count(t, `SELECT count(*) FROM user_sessions WHERE auth_method = 'password' AND mfa_verified_at IS NOT NULL`); n != 1 {
		t.Errorf("%d", n)
	}
}

func TestPasskeysAndTheWaysIn(t *testing.T) {
	a := onLocalhost(t)
	member, root := a.signedInAs(t, "member@example.com"), a.signedInAs(t, "superadmin@example.com")
	phone := newDevice(t, a.url)
	member.addPasskey(phone, "Phone")
	id := a.user(t, "member@example.com")
	only := "/api/v1/security/passkeys/" + member.passkeys().Items[0].ID.String()
	// An account with no password and no other way in keeps its only passkey.
	a.exec(t, `DELETE FROM user_credentials WHERE user_id = $1`, id)
	refusedWith(t, member.remove(only, object{"currentPassword": ""}), 409, "", "only way")

	// A copy of one's data names them.
	if r := member.get("/api/v1/profile/export"); !strings.Contains(r.raw, "Phone") || strings.Contains(r.raw, "publicKey") {
		t.Errorf("%d", r.status)
	}
	// An administrator helping someone back in takes away what someone else may hold, once the link is followed.
	a.sent(t)
	root.want(204, root.post(userAt(id, "/recovery"), proof(object{"email": "back@example.org"})))
	token := ""
	for _, m := range a.sent(t) {
		if m.To == "back@example.org" {
			token = tokenIn(t, m)
		}
	}
	back := a.browser(t)
	back.want(200, back.post("/api/v1/auth/email/verify", object{"token": token, "password": "another long password"}))
	if n := a.count(t, `SELECT count(*) FROM user_passkeys WHERE user_id = $1`, id); n != 0 {
		t.Errorf("%d passkeys outlived the recovery", n)
	}
	// Deleting an account removes them too.
	other := a.signedInAs(t, "teamadmin@example.com")
	other.addPasskey(newDevice(t, a.url), "Key")
	deleted := a.user(t, "teamadmin@example.com")
	root.want(204, root.remove(userAt(deleted), proof(object{})))
	if n := a.count(t, `SELECT count(*) FROM user_passkeys WHERE user_id = $1`, deleted); n != 0 {
		t.Errorf("%d passkeys outlived the account", n)
	}
	if _, err := a.modules.Auth.PasskeysOf(context.Background(), deleted); err != nil {
		t.Error(err)
	}
}

// Reached by a network address alone, browsers offer no passkeys, so neither does the application.
func TestWithoutAHostNameThereAreNoPasskeys(t *testing.T) {
	a := withAcme(t)
	member := a.signedInAs(t, "member@example.com")
	if v := member.passkeys(); v.Available {
		t.Error("offered")
	}
	member.want(403, member.post("/api/v1/security/passkeys/options", object{"currentPassword": password}))
	visitor := a.browser(t)
	visitor.want(403, visitor.post("/api/v1/auth/passkey/options", nil))
}
