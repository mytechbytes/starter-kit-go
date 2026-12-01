package auth

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"starterkit/internal/modules/security"
	"starterkit/internal/platform/httpx"
)

type passwordProof struct {
	CurrentPassword string `json:"currentPassword"`
}

type passwordChange struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type emailChange struct {
	Email           string `json:"email"`
	CurrentPassword string `json:"currentPassword"`
}

type phoneChange struct {
	Phone           string `json:"phone"`
	Country         string `json:"country"`
	CurrentPassword string `json:"currentPassword"`
}

type phoneCode struct {
	Phone string `json:"phone"`
	Code  string `json:"code"`
}

type codeOnly struct {
	Code string `json:"code"`
}

type secondProofRequest struct {
	CurrentPassword string `json:"currentPassword"`
	Code            string `json:"code"`
}

type enrollmentResponse struct {
	Secret string `json:"secret"`
	URL    string `json:"url"`
	QR     string `json:"qr"`
}

type recoveryCodesResponse struct {
	RecoveryCodes []string `json:"recoveryCodes"`
}

// AccountRoutes adds the addresses where a signed-in person manages what they sign in with. Each concerns the caller's
// own account only.
func (h Handler) AccountRoutes(r chi.Router) {
	handle := h.Responder.Handle
	read := h.Guard.Require("own:security.security.read")
	change := h.Guard.Require("own:security.security.update")
	leave := h.Guard.Require("own:profile.account.delete")

	r.With(read).Get("/security", handle(h.overview))
	r.With(change).Delete("/security/identities/{provider}", handle(h.disconnect))
	r.With(change).Post("/security/mfa/setup", handle(h.setUpTwoStep))
	r.With(change).Post("/security/mfa/enable", handle(h.turnOnTwoStep))
	r.With(change).Post("/security/mfa/disable", handle(h.turnOffTwoStep))
	r.With(change).Post("/security/mfa/recovery-codes", handle(h.newRecoveryCodes))
	r.With(change).Post("/auth/oauth/{provider}/link", handle(h.connectProvider))
	h.ownPasskeyRoutes(r, read, change)

	r.With(change).Post("/profile/password", handle(h.changePassword))
	r.With(change).Post("/profile/email", handle(h.changeEmail))
	r.With(change).Post("/profile/email/resend", handle(h.resendEmail))
	r.With(change).Delete("/profile/email/pending", handle(h.cancelEmail))
	r.With(change).Post("/profile/phone/code", handle(h.requestPhone))
	r.With(change).Post("/profile/phone/verify", handle(h.confirmPhone))
	r.With(change).Delete("/profile/phone", handle(h.removePhone))
	r.With(leave).Post("/profile/deactivate", handle(h.deactivate))
	r.With(leave).Post("/profile/delete", handle(h.deleteAccount))
}

func (h Handler) overview(w http.ResponseWriter, r *http.Request) error {
	overview, err := h.Service.Overview(r.Context())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, overview)
	return nil
}

func (h Handler) disconnect(w http.ResponseWriter, r *http.Request) error {
	return send(w, r, func(ctx context.Context, in passwordProof) error {
		return h.Service.Disconnect(ctx, security.Method(chi.URLParam(r, "provider")), in.CurrentPassword)
	})
}

func (h Handler) setUpTwoStep(w http.ResponseWriter, r *http.Request) error {
	var in passwordProof
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	e, err := h.Service.SetUpTwoStep(r.Context(), in.CurrentPassword)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, enrollmentResponse{Secret: e.Secret, URL: e.URL, QR: e.QR})
	return nil
}

// codes reads a body and answers with the recovery codes it leads to.
func codes[T any](w http.ResponseWriter, r *http.Request, perform func(context.Context, T) ([]string, error)) error {
	var in T
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	list, err := perform(r.Context(), in)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, recoveryCodesResponse{RecoveryCodes: list})
	return nil
}

func (h Handler) turnOnTwoStep(w http.ResponseWriter, r *http.Request) error {
	return codes(w, r, func(ctx context.Context, in codeOnly) ([]string, error) { return h.Service.TurnOnTwoStep(ctx, in.Code) })
}

func (h Handler) turnOffTwoStep(w http.ResponseWriter, r *http.Request) error {
	return send(w, r, func(ctx context.Context, in secondProofRequest) error {
		return h.Service.TurnOffTwoStep(ctx, in.CurrentPassword, in.Code)
	})
}

func (h Handler) newRecoveryCodes(w http.ResponseWriter, r *http.Request) error {
	return codes(w, r, func(ctx context.Context, in secondProofRequest) ([]string, error) {
		return h.Service.NewRecoveryCodes(ctx, in.CurrentPassword, in.Code)
	})
}

func (h Handler) changePassword(w http.ResponseWriter, r *http.Request) error {
	return send(w, r, func(ctx context.Context, in passwordChange) error {
		return h.Service.ChangePassword(ctx, in.CurrentPassword, in.NewPassword)
	})
}

func (h Handler) changeEmail(w http.ResponseWriter, r *http.Request) error {
	return send(w, r, func(ctx context.Context, in emailChange) error {
		return h.Service.RequestEmailChange(ctx, in.Email, in.CurrentPassword)
	})
}

// done performs something that needs nothing from the body.
func done(w http.ResponseWriter, r *http.Request, perform func(context.Context) error) error {
	if err := perform(r.Context()); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) resendEmail(w http.ResponseWriter, r *http.Request) error {
	return done(w, r, h.Service.ResendEmailLink)
}

func (h Handler) cancelEmail(w http.ResponseWriter, r *http.Request) error {
	return done(w, r, h.Service.CancelEmailChange)
}

func (h Handler) requestPhone(w http.ResponseWriter, r *http.Request) error {
	var in phoneChange
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	phone, err := h.Service.RequestPhoneChange(r.Context(), in.Phone, in.Country, in.CurrentPassword)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, codeResponse{
		Phone: phone, ResendAfterSeconds: int(CodeResend.Seconds()), ExpiresInSeconds: int(CodeLifetime.Seconds()),
	})
	return nil
}

func (h Handler) confirmPhone(w http.ResponseWriter, r *http.Request) error {
	return send(w, r, func(ctx context.Context, in phoneCode) error {
		return h.Service.ConfirmPhoneChange(ctx, in.Phone, in.Code)
	})
}

func (h Handler) removePhone(w http.ResponseWriter, r *http.Request) error {
	return send(w, r, func(ctx context.Context, in passwordProof) error {
		return h.Service.RemovePhone(ctx, in.CurrentPassword)
	})
}

// closing performs something that ends the account's use, and has the browser forget the sign-in.
func (h Handler) closing(w http.ResponseWriter, r *http.Request, perform func(context.Context, string) error) error {
	var in passwordProof
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := perform(r.Context(), in.CurrentPassword); err != nil {
		return err
	}
	h.Cookies.Clear(w)
	httpx.NoContent(w)
	return nil
}

func (h Handler) deactivate(w http.ResponseWriter, r *http.Request) error {
	return h.closing(w, r, h.Service.Deactivate)
}

func (h Handler) deleteAccount(w http.ResponseWriter, r *http.Request) error {
	return h.closing(w, r, h.Service.Delete)
}
