package shop

import (
	"context"

	"app/internal/httpx"
	"app/internal/views/components"
)

func formTitle(id, what string) string {
	if id == "" {
		return "New " + what
	}
	return "Edit " + what
}

func formAction(base, id string) string {
	if id == "" {
		return base
	}
	return base + "/" + id
}

func stockOptions() []components.Option {
	var o []components.Option
	for _, s := range StockStatuses {
		o = append(o, components.Option{Value: s, Label: stockLabel(s)})
	}
	return o
}

func orderStatusOptions() []components.Option {
	var o []components.Option
	for _, s := range OrderStatuses {
		o = append(o, components.Option{Value: s, Label: s})
	}
	return o
}

func orChoose(s string) string {
	if s == "" {
		return "Choose…"
	}
	return s
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

func tableTitle(t string) string {
	switch t {
	case Brands:
		return "Brands"
	case Categories:
		return "Categories"
	}
	return "Subcategories"
}

func singular(t string) string {
	switch t {
	case Brands:
		return "brand"
	case Categories:
		return "category"
	}
	return "subcategory"
}

func catName(cats []Term, id string) string {
	for _, c := range cats {
		if c.ID == id {
			return c.Name
		}
	}
	return ""
}

func catOptions(cats []Term) []components.Option {
	o := []components.Option{{Value: "", Label: "Choose…"}}
	for _, c := range cats {
		o = append(o, components.Option{Value: c.ID, Label: c.Name})
	}
	return o
}

func moveHint(n int) string {
	if n == 0 {
		return ""
	}
	return "Changing the category also moves its " + itoa(n) + " products."
}

func waCustomer(o *Order) string {
	s := httpx.Site{WhatsApp: o.Phone}
	return s.WhatsAppURL("Namaste " + o.Name + ", this is about your order #" + shortID(o.ID) + ".")
}

var topicLabels = map[string]string{"price": "Price / discount", "fit": "Which part fits", "subsidy": "Subsidy / loan", "repair": "Repair advice", "other": "Other"}

var timeLabels = map[string]string{"now": "As soon as possible", "morning": "Morning 9–12", "afternoon": "Afternoon 12–4", "evening": "Evening 4–8"}

func textHint(key string) string {
	if key == "address" {
		return ""
	}
	return "Paragraphs and points (start lines with •) are kept as typed."
}

func textRows(key string) string {
	if key == "address" {
		return "3"
	}
	return "8"
}

func inputType(t string) string {
	switch t {
	case "tel", "email", "url", "time":
		return t
	}
	return "text"
}

func posterPhone(ctx context.Context) string { return httpx.VD(ctx).Site.Phone }

func photoLabel(f SettingField) string {
	if f.Key == "owner_photo" {
		return "Owner photo (builds trust – shown on home and About)"
	}
	return f.Label
}
