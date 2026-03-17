package middleware

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	goredis "github.com/redis/go-redis/v9"
)

// SDKSigningMiddleware verifies HMAC-signed SDK requests using a shared secret.
type SDKSigningMiddleware struct {
	redis  *goredis.Client
	secret []byte
}

func NewSDKSigningMiddleware(redis *goredis.Client, secret string) *SDKSigningMiddleware {
	return &SDKSigningMiddleware{redis: redis, secret: []byte(secret)}
}

// RequireSigned validates X-Signature, X-Timestamp and X-Nonce headers.
// Signature format: hex(HMAC_SHA256(body + "\n" + timestamp + "\n" + nonce, secret)).
func (m *SDKSigningMiddleware) RequireSigned(c *fiber.Ctx) error {
	sig := c.Get("X-Signature")
	ts := c.Get("X-Timestamp")
	nonce := c.Get("X-Nonce")
	if sig == "" || ts == "" || nonce == "" {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "missing_signature"})
	}

	// Timestamp freshness window.
	tUnix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_timestamp"})
	}
	now := time.Now()
	t := time.Unix(tUnix, 0)
	if now.Sub(t) > 5*time.Minute || t.Sub(now) > 5*time.Minute {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "stale_timestamp"})
	}

	// Replay protection via nonce key.
	key := fmt.Sprintf("sdk:nonce:%s:%s", ts, nonce)
	ok, err := m.redis.SetNX(c.Context(), key, "1", 10*time.Minute).Result()
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "signing_check_failed"})
	}
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "replay_detected"})
	}

	// Verify HMAC.
	mac := hmac.New(sha256.New, m.secret)
	mac.Write(c.Body())
	mac.Write([]byte("\n"))
	mac.Write([]byte(ts))
	mac.Write([]byte("\n"))
	mac.Write([]byte(nonce))
	expected := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(expected), []byte(sig)) {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_signature"})
	}

	return c.Next()
}
