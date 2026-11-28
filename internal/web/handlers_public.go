package web

import (
	"time"

	"github.com/a-h/templ"
	"github.com/gofiber/fiber/v3"

	"app/internal/httpx"
	"app/internal/seo"
	staticfs "app/static"
)

// page renders a static content page with SEO metadata.
func (s *Server) page(comp func() templ.Component, title, desc string) fiber.Handler {
	return func(c fiber.Ctx) error {
		httpx.SetMeta(c, seo.Meta{Title: title, Description: desc, Path: c.Path()})
		return httpx.Render(c, comp())
	}
}

func (s *Server) robots(c fiber.Ctx) error {
	if !s.cfg.IsProd() { // never let staging/dev get indexed
		return c.SendString("User-agent: *\nDisallow: /\n")
	}
	return c.SendString(seo.Robots(s.cfg.BaseURL, s.cfg.AICrawlers, []string{"/account", "/admin", "/login", "/cart", "/checkout", "/orders/", "/lang/"}))
}

func (s *Server) sitemap(c fiber.Ctx) error {
	urls := []seo.URL{{Loc: "/"}, {Loc: "/categories"}, {Loc: "/categories/brands"}, {Loc: "/products"}, {Loc: "/help"},
		{Loc: "/about"}, {Loc: "/privacy"}, {Loc: "/terms"}, {Loc: "/accessibility"}}
	pub, err := s.shop.Repo.Sitemap(c.Context())
	if err != nil {
		return err
	}
	urls = append(urls, pub...)
	b, err := seo.Sitemap(s.cfg.BaseURL, urls)
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, "application/xml; charset=utf-8")
	c.Set(fiber.HeaderCacheControl, "public, max-age=3600")
	return c.Send(b)
}

func (s *Server) llms(c fiber.Ctx) error {
	c.Set(fiber.HeaderContentType, "text/markdown; charset=utf-8")
	return c.SendString(seo.LLMSTxt(httpx.VD(c.Context()).AppName, s.cfg.SiteDescription, s.cfg.BaseURL, map[string][][2]string{
		"Pages":    {{"Home", "/"}, {"Categories", "/categories"}, {"All products", "/products"}, {"Free help (FAQ)", "/help"}, {"About & contact", "/about"}, {"Sitemap", "/sitemap.xml"}},
		"Policies": {{"Privacy notice", "/privacy"}, {"Terms of service", "/terms"}, {"Accessibility", "/accessibility"}},
	}))
}

func (s *Server) securityTxt(c fiber.Ctx) error {
	// RFC 9116. Expires must be < 1 year ahead; computed so it never goes stale.
	exp := time.Now().AddDate(0, 11, 0).UTC().Format(time.RFC3339)
	return c.SendString("Contact: " + s.cfg.SecurityContact + "\nExpires: " + exp + "\nPreferred-Languages: en\nCanonical: " +
		s.cfg.BaseURL + "/.well-known/security.txt\n")
}

func (s *Server) manifest(c fiber.Ctx) error {
	c.Set(fiber.HeaderContentType, "application/manifest+json")
	name := httpx.VD(c.Context()).AppName
	return c.JSON(fiber.Map{
		"name": name, "short_name": name, "start_url": "/", "display": "standalone",
		"background_color": "#ffffff", "theme_color": "#2f7d3a",
		"icons": []fiber.Map{{"src": staticfs.Path("img/favicon.svg"), "sizes": "any", "type": "image/svg+xml"}},
	})
}
