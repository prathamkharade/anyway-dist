package shop

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"app/internal/httpx"
	"app/internal/i18n"
	"app/internal/listing"
	"app/internal/media"
	"app/internal/views/components"
)

// CardNameMax limits names on product cards; CSS line-clamp then shows "…" after two lines.
const CardNameMax = 90

func shortName(s string) string {
	if r := []rune(s); len(r) > CardNameMax {
		return string(r[:CardNameMax-1]) + "…"
	}
	return s
}

func pic(pics map[string]*media.Media, id *string) *media.Media {
	if id == nil {
		return nil
	}
	if m, ok := pics[*id]; ok && m.Status == "ready" {
		return m
	}
	return nil
}

func termName(ctx context.Context, t Term) string { return i18n.Pick(ctx, t.Name, t.NameHI, t.NameMR) }

func unitLabel(ctx context.Context, unit int) string {
	if unit <= 1 {
		return i18n.T(ctx, "p.unit_one")
	}
	return i18n.Tf(ctx, "p.unit_n", unit)
}

func saving(ctx context.Context, price int64, orig *int64) string {
	if orig == nil || *orig <= price {
		return ""
	}
	return i18n.Tf(ctx, "p.save", INR(*orig-price))
}

func hasOld(price int64, orig *int64) bool { return orig != nil && *orig > price }

func waProduct(ctx context.Context, name, link string) string {
	return httpx.VD(ctx).Site.WhatsAppURL(i18n.Tf(ctx, "p.wa_msg", name, link))
}

func shareURL(ctx context.Context, name, link string) string {
	return "https://wa.me/?text=" + url.QueryEscape(name+" – "+link)
}

func itoa(n int) string { return strconv.Itoa(n) }

// withParam returns base?<current filters> with one param replaced (chip links, no-JS friendly).
func withParam(base string, cur url.Values, key, val string) string {
	v := url.Values{}
	for k, vals := range cur {
		if k == "page" || k == key || len(vals) == 0 {
			continue
		}
		v[k] = vals
	}
	if key == "cat" {
		v.Del("sub")
	}
	if val != "" {
		v.Set(key, val)
	}
	if len(v) == 0 {
		return base
	}
	return base + "?" + v.Encode()
}

func pageURL(base string, p listing.Params, n int) string { return p.WithPage(n).URL(base) }

func statusTone(s string) string {
	switch s {
	case "new":
		return "warning"
	case "called", "confirmed", "dispatched":
		return "info"
	case "delivered":
		return "success"
	case "cancelled":
		return "danger"
	}
	return "neutral"
}

func stockTone(s string) string {
	switch s {
	case "in_stock":
		return "success"
	case "low", "on_order":
		return "warning"
	}
	return "danger"
}

var stockLabels = map[string]string{"in_stock": "In stock", "low": "Low stock", "out_of_stock": "Out of stock", "on_order": "Ordered from supplier"}

func stockLabel(s string) string { return stockLabels[s] }

func about(ctx context.Context) string {
	s := httpx.VD(ctx).Site
	return i18n.Pick(ctx, s.AboutEN, s.AboutHI, s.AboutMR)
}

func shortID(id string) string {
	if len(id) >= 8 {
		return id[len(id)-8:]
	}
	return id
}

func initial(name string) string {
	for _, r := range name {
		return string(r)
	}
	return "?"
}

// lowerAll joins all names for the instant list filter (data-name attribute).
func lowerAll(names ...string) string { return strings.ToLower(strings.Join(names, " ")) }

func contains(list []string, v string) bool { return slices.Contains(list, v) }

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// smallest returns the smallest image variant (gallery thumbnails).
func smallest(m *media.Media) string {
	best, w := m.Best(), 1<<30
	for _, v := range m.Variants {
		if strings.HasPrefix(v.Name, "w") && v.Width > 0 && v.Width < w {
			best, w = v.Name, v.Width
		}
	}
	return best
}

func sortOptions(ctx context.Context) [][2]string {
	return [][2]string{{"pop", i18n.T(ctx, "list.sort_pop")}, {"low", i18n.T(ctx, "list.sort_low")},
		{"high", i18n.T(ctx, "list.sort_high")}, {"new", i18n.T(ctx, "list.sort_new")}}
}

func topicOptions(ctx context.Context) []components.Option {
	var o []components.Option
	for _, t := range Topics {
		o = append(o, components.Option{Value: t, Label: i18n.T(ctx, "topic."+t)})
	}
	return o
}

func timeOptions(ctx context.Context) []components.Option {
	var o []components.Option
	for _, t := range Times {
		o = append(o, components.Option{Value: t, Label: i18n.T(ctx, "time."+t)})
	}
	return o
}

func crumbs(ctx context.Context, v ProductView) [][2]string {
	c := [][2]string{{i18n.T(ctx, "cat.title"), "/categories"}}
	if v.Category != nil {
		c = append(c, [2]string{termName(ctx, *v.Category), "/categories/" + v.Category.ID})
	}
	if v.Sub != nil {
		c = append(c, [2]string{termName(ctx, *v.Sub), "/sub/" + v.Sub.ID})
	}
	return append(c, [2]string{shortName(v.P.Name), ""})
}
