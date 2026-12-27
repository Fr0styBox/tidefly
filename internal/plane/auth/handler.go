package auth

import (
	"net/http"
	"os"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/danielgtaylor/huma/v2"
	"gorm.io/gorm"
)

type Handler struct {
	svc *AuthService
	log *logger.Logger
	// formerDomain is the base domain the cookie used to be set for.
	formerDomain string
}

// NewHandler wires db + jwt + tokenStore into AuthService and returns a Handler.
// baseDomain is the Traefik base domain ("" in dev).
func NewHandler(db *gorm.DB, jwtSvc *JWTService, tokenStore *TokenStore, log *logger.Logger, baseDomain string) *Handler {
	store := NewStore(db)
	svc := NewAuthService(store, jwtSvc, tokenStore)
	return &Handler{svc: svc, log: log, formerDomain: baseDomain}
}

// ── Token response ────────────────────────────────────────────────────────────

type tokenOutput struct {
	Body struct {
		AccessToken string    `json:"access_token"`
		TokenType   string    `json:"token_type"`
		ExpiresIn   int       `json:"expires_in"`
		ExpiresAt   time.Time `json:"expires_at"`
	}
}

func newTokenOutput(accessToken string) *tokenOutput {
	out := &tokenOutput{}
	out.Body.AccessToken = accessToken
	out.Body.TokenType = "Bearer"
	out.Body.ExpiresIn = 15 * 60
	out.Body.ExpiresAt = time.Now().Add(15 * time.Minute)
	return out
}

// ── Cookie helpers ────────────────────────────────────────────────────────────

// formerCookieName is the cookie that was set for the whole base domain.
const formerCookieName = "tfy_rt"

// RefreshCookieName names the session cookie, also read by the Traefik
// ForwardAuth handler. Browsers keep a __Host- cookie to the host that set it and
// let no other host plant one. That takes HTTPS, so development does without.
func RefreshCookieName() string {
	if isDev() {
		return formerCookieName
	}
	return "__Host-" + formerCookieName
}

// expireFormerCookie removes the cookie that was set for the base domain.
func (h *Handler) expireFormerCookie(ctx huma.Context) {
	if h.formerDomain == "" {
		return
	}
	ctx.AppendHeader("Set-Cookie", (&http.Cookie{
		Name:     formerCookieName,
		Path:     "/",
		Domain:   h.formerDomain,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   !isDev(),
	}).String())
}

func (h *Handler) setRefreshCookie(ctx huma.Context, token string) {
	ctx.AppendHeader("Set-Cookie", (&http.Cookie{
		Name:     RefreshCookieName(),
		Value:    token,
		Path:     "/",
		MaxAge:   7 * 24 * 60 * 60,
		HttpOnly: true,
		Secure:   !isDev(),
		SameSite: http.SameSiteLaxMode,
	}).String())
	h.expireFormerCookie(ctx)
}

func (h *Handler) clearRefreshCookie(ctx huma.Context) {
	ctx.AppendHeader("Set-Cookie", (&http.Cookie{
		Name: RefreshCookieName(),
		// Path MUST match the Set-Cookie above, otherwise the browser keeps it.
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   !isDev(),
		SameSite: http.SameSiteLaxMode,
	}).String())
	h.expireFormerCookie(ctx)
}

func getRefreshCookie(ctx huma.Context) string {
	c, _ := huma.ReadCookie(ctx, RefreshCookieName())
	if c == nil {
		return ""
	}
	return c.Value
}

func isDev() bool { return os.Getenv("APP_ENV") == "development" }
