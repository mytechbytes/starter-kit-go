package app_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"starterkit/internal/platform/storage"
)

type profile struct {
	User struct {
		Name, Status string
		Email        *string
		JobTitle     *string
		AvatarURL    *string
	}
	FirstName, LastName, Timezone, Language string
	Company, Country, City, DateOfBirth     *string
	CustomFields                            map[string]string
	Fields                                  []struct{ Key string }
	Completion                              struct {
		Percent int
		Missing []string
	}
}

// signedIn is a browser signed in to a sample account.
func (s site) signedInAs(t *testing.T, email string) *browser {
	t.Helper()
	b := s.browser(t)
	b.want(200, b.signIn(email, password))
	return b
}

func form(changes object) object {
	base := object{"firstName": "Jordan", "lastName": "Lee", "name": "Jordan Lee", "timezone": "UTC", "language": "en"}
	for k, v := range changes {
		base[k] = v
	}
	return base
}

func TestProfile(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.signedInAs(t, "member@example.com")
	var p profile
	b.want(200, b.get("/api/v1/profile")).into(t, &p)
	if p.FirstName != "Jordan" || p.Timezone != "UTC" || p.Completion.Percent != 50 || strings.Join(p.Completion.Missing, ",") != "Picture,Mobile number,Company,Country" {
		t.Fatalf("%+v", p)
	}

	r := b.want(422, b.patch("/api/v1/profile", object{"name": " ", "timezone": "Mars/Olympus", "language": "tlh", "country": "India",
		"dateOfBirth": "2999-01-01", "company": strings.Repeat("x", 81)}))
	for _, field := range []string{"name", "timezone", "language", "country", "dateOfBirth", "company"} {
		if r.body.Error.Fields[field] == "" {
			t.Errorf("nothing said about %s: %s", field, r.raw)
		}
	}
	b.want(422, b.patch("/api/v1/profile", form(object{"timezone": "Local"})))
	// What changes another way cannot be slipped in here.
	for _, field := range []string{"email", "phone", "roleId", "status"} {
		b.want(400, b.patch("/api/v1/profile", form(object{field: "x"})))
	}

	b.want(200, b.patch("/api/v1/profile", form(object{"name": "JL", "jobTitle": "Engineer", "company": "Acme", "country": "in",
		"timezone": "Asia/Kolkata", "language": "hi", "city": "Pune", "dateOfBirth": "1990-05-01"}))).into(t, &p)
	if p.User.Name != "JL" || *p.Country != "IN" || p.Timezone != "Asia/Kolkata" || *p.DateOfBirth != "1990-05-01" || p.Completion.Percent != 75 {
		t.Fatalf("%+v", p)
	}
	// Empty clears.
	b.want(200, b.patch("/api/v1/profile", form(nil))).into(t, &p)
	if p.Company != nil || p.City != nil || p.DateOfBirth != nil {
		t.Errorf("%+v", p)
	}
	if n := s.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'profile.updated' AND actor_user_id = $1`, s.user(t, "member@example.com")); n != 2 {
		t.Errorf("changes recorded = %d", n)
	}
	b.want(401, s.browser(t).patch("/api/v1/profile", form(nil)))
}

func TestCustomProfileFields(t *testing.T) {
	s := serve(t, seeded(t))
	s.exec(t, `UPDATE system_settings SET value = $1 WHERE key = 'profile_fields'`, `[
		{"key":"employee","label":"Employee number","type":"number","required":true},
		{"key":"shirt","label":"Shirt size","type":"select","options":["S","M"],"required":false},
		{"key":"joined","label":"Joined on","type":"date","required":false}]`)
	b := s.signedInAs(t, "member@example.com")
	var p profile
	b.want(200, b.get("/api/v1/profile")).into(t, &p)
	if len(p.Fields) != 3 || !strings.Contains(strings.Join(p.Completion.Missing, ","), "Employee number") {
		t.Fatalf("%+v", p)
	}
	r := b.want(422, b.patch("/api/v1/profile", form(object{"customFields": object{"shirt": "XL", "joined": "soon", "unknown": "x"}})))
	for _, key := range []string{"employee", "shirt", "joined", "unknown"} {
		if r.body.Error.Fields["customFields."+key] == "" {
			t.Errorf("nothing said about %s: %s", key, r.raw)
		}
	}
	b.want(200, b.patch("/api/v1/profile", form(object{"customFields": object{"employee": "42", "shirt": "M"}}))).into(t, &p)
	if p.CustomFields["employee"] != "42" || p.CustomFields["shirt"] != "M" {
		t.Errorf("%+v", p.CustomFields)
	}
}

func picture(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{G: 200, A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// stored counts the files in the site's storage.
func (s site) stored(t *testing.T) int {
	t.Helper()
	n := 0
	root := s.uploads
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			n++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

var _ storage.Store = (*storage.Local)(nil)

func TestPictures(t *testing.T) {
	s := serve(t, seeded(t))
	owner := s.signedInAs(t, "owner@example.com")
	var p profile
	owner.want(200, owner.upload("/api/v1/profile/avatar", "picture", picture(t, 640, 400))).into(t, &p)
	if p.User.AvatarURL == nil {
		t.Fatalf("%+v", p)
	}
	address := *p.User.AvatarURL

	r := owner.want(200, owner.get(address))
	img, err := jpeg.Decode(strings.NewReader(r.raw))
	if err != nil || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("served %v %v", img, err)
	}
	if r.header.Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(r.header.Get("Cache-Control"), "private") || r.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers %v", r.header)
	}
	me := owner.want(200, owner.get("/api/v1/auth/me"))
	if !strings.Contains(me.raw, address) {
		t.Errorf("the session does not carry the picture: %s", me.raw)
	}

	// Who may see it: someone in a team with its owner, and those who may view users.
	for email, want := range map[string]int{"member@example.com": 200, "admin@example.com": 200, "outsider@example.com": 404} {
		b := s.signedInAs(t, email)
		b.want(want, b.get(address))
	}
	s.browser(t).want(401, s.browser(t).get(address))
	owner.want(404, owner.get("/api/v1/files/not-an-id"))

	// A new one replaces the old, which goes.
	owner.want(200, owner.upload("/api/v1/profile/avatar", "picture", picture(t, 100, 100))).into(t, &p)
	if *p.User.AvatarURL == address {
		t.Error("the address did not change")
	}
	owner.want(404, owner.get(address))
	if n := s.stored(t); n != 1 {
		t.Errorf("stored files = %d", n)
	}

	for name, data := range map[string][]byte{
		"text":     []byte("<script>alert(1)</script>"),
		"svg":      []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`),
		"too big":  append(picture(t, 10, 10), make([]byte, 5<<20)...),
		"far over": make([]byte, 7<<20),
	} {
		if r := owner.upload("/api/v1/profile/avatar", "picture", data); r.status != 422 || r.body.Error.Fields["picture"] == "" {
			t.Errorf("%s: %d %s", name, r.status, r.raw)
		}
	}
	owner.want(422, owner.upload("/api/v1/profile/avatar", "something-else", picture(t, 10, 10)))
	s.browser(t).want(401, s.browser(t).upload("/api/v1/profile/avatar", "picture", picture(t, 10, 10)))

	owner.want(200, owner.remove("/api/v1/profile/avatar", nil)).into(t, &p)
	if s.stored(t) != 0 || s.count(t, `SELECT count(*) FROM files`) != 0 {
		t.Error("the picture was kept")
	}
	owner.want(200, owner.remove("/api/v1/profile/avatar", nil))
}

func TestExport(t *testing.T) {
	s := serve(t, seeded(t))
	b := s.signedInAs(t, "member@example.com")
	b.want(401, b.signIn("member@example.com", "wrong"))
	r := b.want(200, b.get("/api/v1/profile/export"))
	var data map[string]any
	r.into(t, &data)
	for _, part := range []string{"exportedAt", "profile", "signInMethods", "consents", "sessions", "signIns", "securityActivity", "teams"} {
		if data[part] == nil {
			t.Errorf("no %s in %s", part, r.raw)
		}
	}
	var hash string
	if err := s.db.Pool.QueryRow(context.Background(), `SELECT password_hash FROM user_credentials LIMIT 1`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{password, "$argon2id$", "token_hash", "owner@example.com", "Globex"} {
		if strings.Contains(r.raw, secret) {
			t.Errorf("the export holds %q", secret)
		}
	}
}
