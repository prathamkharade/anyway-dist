package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"app/internal/audit"
	"app/internal/database"
	"app/internal/notify"
	"app/internal/security"
)

// NormalizeIndianPhone turns "98765 43210", "098765..." or "+91 98765..." into +919876543210.
// Returns "" when it is not a valid Indian mobile number.
func NormalizeIndianPhone(s string) string {
	p := security.NormalizePhone(s)
	p = strings.TrimPrefix(p, "+")
	if len(p) == 12 && strings.HasPrefix(p, "91") {
		p = p[2:]
	}
	p = strings.TrimPrefix(p, "0")
	if len(p) != 10 || p[0] < '6' {
		return ""
	}
	return "+91" + p
}

// StartPhoneLogin sends a 6-digit SMS code. Sign-up and sign-in are the same flow.
// The code is returned so demo mode can show it on screen; callers must not log it.
func (s *Service) StartPhoneLogin(ctx context.Context, phone, ip string) (string, error) {
	bidx := s.phoneIndex(phone)
	if err := s.checkOTPRate(ctx, bidx, "phone_login"); err != nil {
		return "", err
	}
	code := security.OTPCode(otpDigits)
	enc, err := s.keys.Encrypt(phone, "otp_codes.target")
	if err != nil {
		return "", err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO otp_codes (purpose, target_bidx, target_enc, code_hash, expires_at)
		VALUES ('phone_login', $1, $2, $3, $4)`,
		bidx, enc, security.HashOTP(s.cfg.BlindIndexKey, "phone_login", string(bidx), code), time.Now().Add(otpTTL)); err != nil {
		return "", err
	}
	audit.Log(ctx, s.pool, "", "auth.code_sent", "sms", nil, ip)
	return code, s.queue.Enqueue(ctx, "sms.send", notify.SMS{To: phone, Body: code + " is your " + s.cfg.AppName + " login code. Valid 10 minutes. Do not share it.", Vars: map[string]string{"otp": code}})
}

// VerifyPhoneLogin checks the code and returns the user, creating a customer account on first sign-in.
func (s *Service) VerifyPhoneLogin(ctx context.Context, phone, code, ip string) (*User, bool, error) {
	bidx := s.phoneIndex(phone)
	var id string
	var hash []byte
	var attempts int
	err := s.pool.QueryRow(ctx, `SELECT id, code_hash, attempts FROM otp_codes
		WHERE target_bidx = $1 AND purpose = 'phone_login' AND used_at IS NULL AND expires_at > now()
		ORDER BY created_at DESC LIMIT 1`, bidx).Scan(&id, &hash, &attempts)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && attempts >= otpMaxAttempts) {
		return nil, false, ErrInvalidCode
	}
	if err != nil {
		return nil, false, err
	}
	if !security.EqualHash(hash, security.HashOTP(s.cfg.BlindIndexKey, "phone_login", string(bidx), code)) {
		_, _ = s.pool.Exec(ctx, "UPDATE otp_codes SET attempts = attempts + 1 WHERE id = $1", id)
		return nil, false, ErrInvalidCode
	}
	tag, err := s.pool.Exec(ctx, "UPDATE otp_codes SET used_at = now() WHERE target_bidx = $1 AND purpose = 'phone_login' AND used_at IS NULL", bidx)
	if err != nil {
		return nil, false, err
	}
	if tag.RowsAffected() == 0 {
		return nil, false, ErrInvalidCode
	}
	u, err := s.UserByPhone(ctx, phone)
	if err == nil {
		if u.Status != "active" {
			return nil, false, ErrAccountLocked
		}
		_, _ = s.pool.Exec(ctx, "UPDATE users SET last_login_at = now() WHERE id = $1", u.ID)
		return u, false, nil
	}
	if !database.IsNotFound(err) {
		return nil, false, err
	}
	u, err = s.createPhoneUser(ctx, phone, ip)
	return u, err == nil, err
}

func (s *Service) createPhoneUser(ctx context.Context, phone, ip string) (*User, error) {
	enc, err := s.keys.Encrypt(phone, "users.phone")
	if err != nil {
		return nil, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO users (phone_enc, phone_bidx, phone_verified_at, locale, last_login_at)
		VALUES ($1, $2, now(), $3, now()) RETURNING id`, enc, s.phoneIndex(phone), s.cfg.DefaultLocale).Scan(&id); err != nil {
		if database.IsUniqueViolation(err) {
			return s.UserByPhone(ctx, phone)
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO consents (user_id, purpose, version, granted)
		VALUES ($1, 'terms', $2, true), ($1, 'privacy', $3, true), ($1, 'adult', $2, true)`, id, TermsVersion, PrivacyVersion); err != nil {
		return nil, err
	}
	audit.Log(ctx, tx, id, "auth.signup", "phone", nil, ip)
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetUser(ctx, id)
}

func (s *Service) UserByPhone(ctx context.Context, phone string) (*User, error) {
	return s.scanUser(s.pool.QueryRow(ctx, "SELECT "+userCols+" FROM users WHERE phone_bidx = $1", s.phoneIndex(phone)))
}

// LoginUsername is the admin panel login (username + password, admins only).
func (s *Service) LoginUsername(ctx context.Context, username, pw, ip string) (*User, error) {
	var id, hash, status, role string
	err := s.pool.QueryRow(ctx, "SELECT id, COALESCE(password_hash, ''), status, role FROM users WHERE username = $1",
		strings.ToLower(strings.TrimSpace(username))).Scan(&id, &hash, &status, &role)
	if err != nil || hash == "" || role != "admin" {
		security.DummyVerify(pw)
		audit.Log(ctx, s.pool, "", "auth.login_failed", "admin", nil, ip)
		return nil, ErrInvalidLogin
	}
	if ok, err := security.VerifyPassword(pw, hash); err != nil || !ok {
		audit.Log(ctx, s.pool, id, "auth.login_failed", "admin", nil, ip)
		return nil, ErrInvalidLogin
	}
	if status != "active" {
		return nil, ErrAccountLocked
	}
	_, _ = s.pool.Exec(ctx, "UPDATE users SET last_login_at = now() WHERE id = $1", id)
	return s.GetUser(ctx, id)
}

// EnsureAdmin creates an admin with this username if none exists (seeding / first run).
func (s *Service) EnsureAdmin(ctx context.Context, username, pw string) error {
	h, err := security.HashPassword(pw)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO users (username, password_hash, role, locale) VALUES ($1, $2, 'admin', 'en')
		ON CONFLICT (username) DO NOTHING`, username, h)
	return err
}

// EnsureCustomer creates a phone customer (demo seeding) and returns its id.
func (s *Service) EnsureCustomer(ctx context.Context, phone, name, address string) (string, error) {
	if u, err := s.UserByPhone(ctx, phone); err == nil {
		return u.ID, nil
	}
	u, err := s.createPhoneUser(ctx, phone, "")
	if err != nil {
		return "", err
	}
	return u.ID, s.UpdateCustomer(ctx, u.ID, name, address)
}

// Address returns the decrypted saved delivery address.
func (s *Service) Address(ctx context.Context, userID string) (string, error) {
	var enc []byte
	if err := s.pool.QueryRow(ctx, "SELECT address_enc FROM users WHERE id = $1", userID).Scan(&enc); err != nil {
		return "", err
	}
	return s.keys.MustDecrypt(enc, "users.address"), nil
}

// UpdateCustomer saves name + delivery address.
func (s *Service) UpdateCustomer(ctx context.Context, userID, name, address string) error {
	n, err := s.keys.Encrypt(name, "users.name")
	if err != nil {
		return err
	}
	a, err := s.keys.Encrypt(address, "users.address")
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, "UPDATE users SET name_enc = $2, address_enc = $3, updated_at = now() WHERE id = $1", userID, n, a)
	return err
}

// SetLocale stores the preferred UI language.
func (s *Service) SetLocale(ctx context.Context, userID, locale string) {
	_, _ = s.pool.Exec(ctx, "UPDATE users SET locale = $2 WHERE id = $1", userID, locale)
}
