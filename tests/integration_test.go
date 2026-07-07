package tests

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func serverURL() string {
	if u := os.Getenv("SERVER_URL"); u != "" {
		return u
	}
	return "http://localhost:8080"
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// uniqueID prevents cross-test counter pollution in Redis.
func uniqueID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

func doRequest(t *testing.T, ip, token string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, serverURL()+"/", nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if ip != "" {
		req.Header.Set("X-Forwarded-For", ip)
	}
	if token != "" {
		req.Header.Set("API_KEY", token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	return resp
}

// send makes a request and logs the result; returns status code.
func send(t *testing.T, label, ip, token string) int {
	t.Helper()
	resp := doRequest(t, ip, token)
	defer resp.Body.Close()

	status := resp.StatusCode
	var indicator string
	switch status {
	case http.StatusOK:
		indicator = "✓ 200 OK"
	case http.StatusTooManyRequests:
		indicator = "✗ 429 TOO MANY REQUESTS"
	default:
		indicator = fmt.Sprintf("? %d", status)
	}
	t.Logf("  %-30s  %s", label, indicator)
	return status
}

// ─────────────────────────────────────────────────────────────────────────────

// TestIPRateLimit verifies that requests from the same IP are capped at maxIP/s.
func TestIPRateLimit(t *testing.T) {
	maxIP := envInt("MAX_REQUESTS_PER_SECOND_IP", 5)
	ip := uniqueID("10.0.0")
	t.Logf("IP limit = %d req/s   |   identifier: %s", maxIP, ip)
	t.Logf("─────────────────────────────────────────────")

	for i := 1; i <= maxIP; i++ {
		got := send(t, fmt.Sprintf("req %d/%d (within limit)", i, maxIP), ip, "")
		if got != http.StatusOK {
			t.Fatalf("req %d: expected 200, got %d", i, got)
		}
	}

	t.Logf("  ↳ limit reached — next request must be blocked")
	got := send(t, fmt.Sprintf("req %d/%d (over limit)", maxIP+1, maxIP), ip, "")
	if got != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after limit, got %d", got)
	}
}

// TestTokenRateLimit verifies token-identified requests are capped at maxToken/s.
func TestTokenRateLimit(t *testing.T) {
	maxToken := envInt("MAX_REQUESTS_PER_SECOND_TOKEN", 10)
	token := uniqueID("tok")
	t.Logf("Token limit = %d req/s   |   token: %s", maxToken, token)
	t.Logf("─────────────────────────────────────────────")

	for i := 1; i <= maxToken; i++ {
		got := send(t, fmt.Sprintf("req %d/%d (within limit)", i, maxToken), "", token)
		if got != http.StatusOK {
			t.Fatalf("req %d: expected 200, got %d", i, got)
		}
	}

	t.Logf("  ↳ token limit reached — next request must be blocked")
	got := send(t, fmt.Sprintf("req %d/%d (over limit)", maxToken+1, maxToken), "", token)
	if got != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after token limit, got %d", got)
	}
}

// TestTokenPrecedenceOverIP proves that a token continues to work even after
// the same IP is blocked, because the token bucket is separate from the IP bucket.
func TestTokenPrecedenceOverIP(t *testing.T) {
	maxIP := envInt("MAX_REQUESTS_PER_SECOND_IP", 5)
	maxToken := envInt("MAX_REQUESTS_PER_SECOND_TOKEN", 10)

	if maxToken <= maxIP {
		t.Skip("token limit must be greater than IP limit for this test to be meaningful")
	}

	ip := uniqueID("172.16.0")
	token := uniqueID("prec-tok")
	t.Logf("IP limit = %d req/s  |  Token limit = %d req/s", maxIP, maxToken)
	t.Logf("IP: %s   Token: %s", ip, token)
	t.Logf("─────────────────────────────────────────────")

	t.Logf("  [phase 1] exhaust IP bucket (no token)")
	for i := 1; i <= maxIP; i++ {
		got := send(t, fmt.Sprintf("  no-token req %d/%d", i, maxIP), ip, "")
		if got != http.StatusOK {
			t.Fatalf("IP warmup req %d: expected 200, got %d", i, got)
		}
	}

	t.Logf("  ↳ IP bucket full — confirm IP is blocked")
	got := send(t, "  no-token req (over IP limit)", ip, "")
	if got != http.StatusTooManyRequests {
		t.Fatalf("IP should be blocked after %d req, got %d", maxIP, got)
	}

	t.Logf("  [phase 2] same IP but WITH token — must use token bucket, not IP bucket")
	for i := 1; i <= maxToken; i++ {
		got = send(t, fmt.Sprintf("  token req %d/%d (token overrides IP)", i, maxToken), ip, token)
		if got != http.StatusOK {
			t.Fatalf("token req %d from blocked IP: expected 200 (token overrides IP), got %d", i, got)
		}
	}

	t.Logf("  ↳ token bucket full — confirm token is now blocked")
	got = send(t, "  token req (over token limit)", ip, token)
	if got != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after token limit, got %d", got)
	}
}

// TestBlockingPersists verifies that every request during the block window gets 429.
func TestBlockingPersists(t *testing.T) {
	maxIP := envInt("MAX_REQUESTS_PER_SECOND_IP", 5)
	ip := uniqueID("10.20.0")
	t.Logf("IP limit = %d req/s   |   identifier: %s", maxIP, ip)
	t.Logf("─────────────────────────────────────────────")

	t.Logf("  [trigger block]")
	for i := 1; i <= maxIP+1; i++ {
		send(t, fmt.Sprintf("  req %d (triggering block)", i), ip, "")
	}

	const blockedChecks = 5
	t.Logf("  [verify block persists for %d consecutive requests]", blockedChecks)
	for i := 1; i <= blockedChecks; i++ {
		got := send(t, fmt.Sprintf("  blocked check %d/%d", i, blockedChecks), ip, "")
		if got != http.StatusTooManyRequests {
			t.Fatalf("blocked check %d: expected 429 during block window, got %d", i, got)
		}
	}
}

// TestBlockingResponseBody validates the exact 429 body text required by the spec.
func TestBlockingResponseBody(t *testing.T) {
	const expected = "you have reached the maximum number of requests or actions allowed within a certain time frame"

	maxIP := envInt("MAX_REQUESTS_PER_SECOND_IP", 5)
	ip := uniqueID("10.30.0")
	t.Logf("─────────────────────────────────────────────")

	t.Logf("  [trigger block]")
	for i := 1; i <= maxIP+1; i++ {
		send(t, fmt.Sprintf("  req %d", i), ip, "")
	}

	t.Logf("  [read body of blocked response]")
	resp := doRequest(t, ip, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	got := strings.TrimSpace(string(body))
	t.Logf("  body: %q", got)
	if got != expected {
		t.Fatalf("wrong body\n  want: %q\n   got: %q", expected, got)
	}
	t.Logf("  ✓ body matches spec exactly")
}
