package shop

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"app/internal/httpx"
)

// SettingKeys are the admin-editable site settings (admin → Settings). Order = form order.
var SettingKeys = []SettingField{
	{"shop_name", "Shop name (header, browser tab, Google results; empty = APP_NAME)", "text"},
	{"logo", "Shop logo (square image works best)", "photo"},
	{"owner_name", "Owner name (shown as 'Call <name> directly')", "text"},
	{"owner_photo", "Owner photo (media id – upload below)", "photo"},
	{"phone", "Phone for calls (e.g. +91 98765 43210)", "tel"},
	{"whatsapp", "WhatsApp number", "tel"},
	{"email", "Email", "email"},
	{"address", "Shop address", "textarea"},
	{"map_url", "Google Maps link", "url"},
	{"opens", "Opens at (HH:MM, 24h)", "time"},
	{"closes", "Closes at (HH:MM, 24h)", "time"},
	{"closed_day", "Weekly closed day (e.g. Sunday, empty = open all week)", "text"},
	{"years", "Years in business (number)", "text"},
	{"farmers", "Farmers helped (e.g. 5,000+)", "text"},
	{"facebook", "Facebook URL", "url"},
	{"instagram", "Instagram URL", "url"},
	{"youtube", "YouTube URL", "url"},
	{"about_en", "About us – English", "textarea"},
	{"about_hi", "About us – Hindi", "textarea"},
	{"about_mr", "About us – Marathi", "textarea"},
}

type SettingField struct{ Key, Label, Type string }

// Settings caches the settings table in memory (read on every request, written rarely).
type Settings struct {
	pool *pgxpool.Pool
	mu   sync.RWMutex
	m    map[string]string
	loc  *time.Location
}

func NewSettings(ctx context.Context, pool *pgxpool.Pool) (*Settings, error) {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		loc = time.FixedZone("IST", 5*3600+1800)
	}
	s := &Settings{pool: pool, loc: loc}
	return s, s.reload(ctx)
}

func (s *Settings) reload(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, "SELECT key, value FROM settings")
	if err != nil {
		return err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		m[k] = v
	}
	s.mu.Lock()
	s.m = m
	s.mu.Unlock()
	return rows.Err()
}

func (s *Settings) All() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]string, len(s.m))
	for k, v := range s.m {
		out[k] = v
	}
	return out
}

// Save upserts the given keys (only known keys) and refreshes the cache.
func (s *Settings) Save(ctx context.Context, values map[string]string) error {
	for _, f := range SettingKeys {
		v, ok := values[f.Key]
		if !ok {
			continue
		}
		if _, err := s.pool.Exec(ctx, `INSERT INTO settings (key, value) VALUES ($1, $2)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, f.Key, v); err != nil {
			return err
		}
	}
	return s.reload(ctx)
}

// Site builds the template view of the settings, including "open now".
func (s *Settings) Site(now time.Time) httpx.Site {
	m := s.All()
	site := httpx.Site{
		ShopName: m["shop_name"], Logo: m["logo"],
		OwnerName: m["owner_name"], OwnerPhoto: m["owner_photo"], Phone: m["phone"], WhatsApp: m["whatsapp"],
		Email: m["email"], Address: m["address"], MapURL: m["map_url"], Opens: m["opens"], Closes: m["closes"],
		ClosedDay: m["closed_day"], Years: m["years"], Farmers: m["farmers"], Facebook: m["facebook"],
		Instagram: m["instagram"], YouTube: m["youtube"], AboutEN: m["about_en"], AboutHI: m["about_hi"], AboutMR: m["about_mr"],
	}
	if site.WhatsApp == "" {
		site.WhatsApp = site.Phone
	}
	if site.OwnerName == "" {
		site.OwnerName = "the owner"
	}
	site.OpenNow = isOpen(now.In(s.loc), site.Opens, site.Closes, site.ClosedDay)
	return site
}

func isOpen(t time.Time, opens, closes, closedDay string) bool {
	if closedDay != "" && t.Weekday().String() == closedDay {
		return false
	}
	o, err1 := time.Parse("15:04", opens)
	c, err2 := time.Parse("15:04", closes)
	if err1 != nil || err2 != nil {
		return true // hours not configured: always show "available"
	}
	m := t.Hour()*60 + t.Minute()
	return m >= o.Hour()*60+o.Minute() && m < c.Hour()*60+c.Minute()
}
