package shop

import (
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"app/internal/validate"
)

// Cart lives in a cookie ("<uuid>.<qty>~…"): no account, no database row, no personal data.
type Cart struct {
	Lines []CartLine
}

type CartLine struct {
	ProductID string
	Qty       int
}

const (
	cartCookie = "cart"
	maxLines   = 30
	MaxQty     = 999
)

func ReadCart(c fiber.Ctx) Cart {
	var cart Cart
	seen := map[string]bool{}
	for _, part := range strings.Split(c.Cookies(cartCookie), "~") {
		id, q, ok := strings.Cut(part, ".")
		n, err := strconv.Atoi(q)
		if !ok || err != nil || !validate.IsUUID(id) || n < 1 || n > MaxQty || seen[id] {
			continue
		}
		seen[id] = true
		cart.Lines = append(cart.Lines, CartLine{ProductID: id, Qty: n})
		if len(cart.Lines) == maxLines {
			break
		}
	}
	return cart
}

func (cart Cart) Count() int {
	n := 0
	for _, l := range cart.Lines {
		n += l.Qty
	}
	return n
}

func (cart Cart) IDs() []string {
	ids := make([]string, len(cart.Lines))
	for i, l := range cart.Lines {
		ids[i] = l.ProductID
	}
	return ids
}

// Set changes a line's quantity (0 removes it; adding a new id appends).
func (cart *Cart) Set(id string, qty int) {
	if qty > MaxQty {
		qty = MaxQty
	}
	for i, l := range cart.Lines {
		if l.ProductID == id {
			if qty <= 0 {
				cart.Lines = append(cart.Lines[:i], cart.Lines[i+1:]...)
			} else {
				cart.Lines[i].Qty = qty
			}
			return
		}
	}
	if qty > 0 && len(cart.Lines) < maxLines {
		cart.Lines = append(cart.Lines, CartLine{ProductID: id, Qty: qty})
	}
}

func (cart Cart) Qty(id string) int {
	for _, l := range cart.Lines {
		if l.ProductID == id {
			return l.Qty
		}
	}
	return 0
}

func WriteCart(c fiber.Ctx, cart Cart, secure bool) {
	parts := make([]string, len(cart.Lines))
	for i, l := range cart.Lines {
		parts[i] = l.ProductID + "." + strconv.Itoa(l.Qty)
	}
	ck := &fiber.Cookie{Name: cartCookie, Value: strings.Join(parts, "~"), Path: "/", HTTPOnly: true, Secure: secure,
		SameSite: fiber.CookieSameSiteLaxMode, MaxAge: int((30 * 24 * time.Hour).Seconds())}
	if len(parts) == 0 {
		ck.MaxAge = -1
	}
	c.Cookie(ck)
}
