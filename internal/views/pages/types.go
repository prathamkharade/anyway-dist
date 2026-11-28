package pages

import "app/internal/validate"

// LoginState drives the two-step mobile OTP sign-in card.
type LoginState struct {
	Step     string // phone | code
	Phone    string // normalised +91… (code step)
	Next     string
	DemoCode string // shown only in DEMO_MODE with the log SMS driver
	SMSOff   bool   // production without an SMS provider yet: ask customers to call / WhatsApp
	Errors   validate.Errors
}

// AdminLoginState is the admin username/password form.
type AdminLoginState struct {
	Username string
	Next     string
	Error    string
}
