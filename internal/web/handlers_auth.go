package web

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v3"

	"app/internal/auth"
	"app/internal/httpx"
	"app/internal/i18n"
	"app/internal/seo"
	"app/internal/validate"
	"app/internal/views/pages"
)

func (s *Server) loginPage(c fiber.Ctx) error {
	next := safeNext(c.Query("next", "/"))
	if httpx.User(c) != nil {
		return httpx.Redirect(c, next)
	}
	httpx.SetMeta(c, seo.Meta{Title: i18n.T(c.Context(), "login.title"), Path: "/login", NoIndex: true})
	return httpx.Render(c, pages.Login(pages.LoginState{Step: "phone", Next: next, SMSOff: s.smsOff(), Errors: validate.Errors{}}))
}

// smsOff: in production with no SMS provider configured yet (waiting for DLT / MSG91),
// codes would never arrive, so phone login is replaced by "call or WhatsApp us".
// Set SMS_PROVIDER=msg91 (+ keys) and redeploy to turn online sign-in on.
func (s *Server) smsOff() bool { return s.cfg.IsProd() && s.cfg.SMSProvider == "log" }

// renderLogin renders only the login card for htmx, or the full page otherwise.
func (s *Server) renderLogin(c fiber.Ctx, status int, st pages.LoginState) error {
	c.Status(status)
	if st.Errors == nil {
		st.Errors = validate.Errors{}
	}
	if httpx.IsPartial(c) {
		return httpx.Render(c, pages.LoginCard(st))
	}
	httpx.SetMeta(c, seoNoIndex(i18n.T(c.Context(), "login.title")))
	return httpx.Render(c, pages.Login(st))
}

func (s *Server) loginStart(c fiber.Ctx) error {
	ctx := c.Context()
	raw := strings.TrimSpace(c.FormValue("phone"))
	st := pages.LoginState{Step: "phone", Phone: raw, Next: safeNext(c.FormValue("next"))}
	phone := auth.NormalizeIndianPhone(raw)
	if s.smsOff() {
		return s.renderLogin(c, fiber.StatusOK, pages.LoginState{Step: "phone", Next: st.Next, SMSOff: true})
	}
	if c.FormValue("website") != "" { // honeypot: bots fill every field
		return s.renderLogin(c, fiber.StatusOK, pages.LoginState{Step: "code", Phone: phone, Next: st.Next})
	}
	v := validate.New()
	v.Check(phone != "", "phone", i18n.T(ctx, "login.bad_phone"))
	v.Check(c.FormValue("adult") == "on", "adult", i18n.T(ctx, "login.adult_req"))
	if !v.OK() {
		st.Errors = v.Errors
		return s.renderLogin(c, fiber.StatusUnprocessableEntity, st)
	}
	code, err := s.auth.StartPhoneLogin(ctx, phone, c.IP())
	if err != nil {
		if errors.Is(err, auth.ErrRateLimited) {
			st.Errors = validate.Errors{"phone": i18n.T(ctx, "login.rate")}
			return s.renderLogin(c, fiber.StatusTooManyRequests, st)
		}
		return err
	}
	st.Step, st.Phone = "code", phone
	if s.cfg.DemoMode && s.cfg.SMSProvider == "log" {
		st.DemoCode = code // demo only: no SMS is sent, so show the code
	}
	return s.renderLogin(c, fiber.StatusOK, st)
}

func (s *Server) loginVerify(c fiber.Ctx) error {
	ctx := c.Context()
	phone := auth.NormalizeIndianPhone(c.FormValue("phone"))
	st := pages.LoginState{Step: "code", Phone: phone, Next: safeNext(c.FormValue("next"))}
	code := strings.ReplaceAll(strings.TrimSpace(c.FormValue("code")), " ", "")
	if phone == "" {
		return httpx.Redirect(c, "/login")
	}
	u, created, err := s.auth.VerifyPhoneLogin(ctx, phone, code, c.IP())
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCode) || errors.Is(err, auth.ErrAccountLocked) {
			st.Errors = validate.Errors{"code": i18n.T(ctx, "login.bad_code")}
			return s.renderLogin(c, fiber.StatusUnprocessableEntity, st)
		}
		return err
	}
	if lang := httpx.VD(ctx).Lang; lang != u.Locale {
		s.auth.SetLocale(ctx, u.ID, lang)
	}
	return s.finishLogin(c, u.ID, created, st.Next)
}

func (s *Server) adminLoginPage(c fiber.Ctx) error {
	next := safeNext(c.Query("next", "/admin"))
	if httpx.User(c).IsAdmin() {
		return httpx.Redirect(c, next)
	}
	httpx.SetMeta(c, seoNoIndex("Admin sign in"))
	return httpx.Render(c, pages.AdminLogin(pages.AdminLoginState{Next: next}))
}

func (s *Server) adminLogin(c fiber.Ctx) error {
	st := pages.AdminLoginState{Username: strings.TrimSpace(c.FormValue("username")), Next: safeNext(c.FormValue("next"))}
	if !strings.HasPrefix(st.Next, "/admin") {
		st.Next = "/admin"
	}
	u, err := s.auth.LoginUsername(c.Context(), st.Username, c.FormValue("password"), c.IP())
	if err != nil {
		if errors.Is(err, auth.ErrInvalidLogin) || errors.Is(err, auth.ErrAccountLocked) {
			st.Error = "Username or password is incorrect."
			httpx.SetMeta(c, seoNoIndex("Admin sign in"))
			return httpx.RenderStatus(c, fiber.StatusUnprocessableEntity, pages.AdminLogin(st))
		}
		return err
	}
	return s.finishLogin(c, u.ID, false, st.Next)
}

func (s *Server) finishLogin(c fiber.Ctx, userID string, created bool, next string) error {
	t, err := s.auth.StartSession(c.Context(), userID, c.Get(fiber.HeaderUserAgent), c.IP())
	if err != nil {
		return err
	}
	s.setAuthCookies(c, t)
	if created {
		httpx.SetFlash(c, "success", "Welcome! Your account is ready.")
	} else {
		httpx.SetFlash(c, "success", "You're signed in.")
	}
	return httpx.Redirect(c, next)
}

func (s *Server) logout(c fiber.Ctx) error {
	if rt := c.Cookies(s.cookieName("rt")); rt != "" {
		s.auth.Logout(c.Context(), rt)
	}
	s.clearAuthCookies(c)
	httpx.SetFlash(c, "info", "You have been signed out.")
	return httpx.Redirect(c, "/")
}
