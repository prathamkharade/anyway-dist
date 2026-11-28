package web

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"app/internal/httpx"
)

// exportData implements the right of access / portability (GDPR Art. 15 & 20).
func (s *Server) exportData(c fiber.Ctx) error {
	b, err := s.privacy.Export(c.Context(), httpx.UserID(c), c.IP())
	if err != nil {
		return err
	}
	c.Attachment("my-data-" + time.Now().Format("2006-01-02") + ".json")
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSONCharsetUTF8)
	return c.Send(b)
}

// deleteAccount implements the right to erasure (GDPR Art. 17).
func (s *Server) deleteAccount(c fiber.Ctx) error {
	if c.FormValue("confirm") != "DELETE" {
		return fiber.NewError(fiber.StatusUnprocessableEntity, `Type DELETE to confirm.`)
	}
	if err := s.privacy.Delete(c.Context(), httpx.UserID(c), c.IP()); err != nil {
		return err
	}
	s.clearAuthCookies(c)
	httpx.SetFlash(c, "info", "Your account and personal data have been deleted.")
	return httpx.Redirect(c, "/")
}
