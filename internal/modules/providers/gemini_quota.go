package providers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/lapplandkyouji/gemini2antigravity/internal/usage"
)

// EndpointUsage is the signed-in Gemini Web page that embeds Google's real
// five-hour and weekly usage limits. It is a page, not a private API.
const EndpointUsage = "https://gemini.google.com/usage"

const (
	defaultQuotaCacheTTL = time.Minute
	quotaPageLimit       = 4 << 20
	quotaRequestTimeout  = 15 * time.Second
)

var quotaHTTPClient = &http.Client{Timeout: quotaRequestTimeout}

// FetchQuota returns Google's real Gemini Web usage limits. The page is fetched
// with the same signed-in cookies as generation, parsed for the two published
// percentage fields, and cached briefly so the model picker can poll cheaply.
//
// When a refresh fails, the last good snapshot is returned with Stale=true and
// Error set. That keeps a transient Google error from turning real percentages
// into an invented fallback; callers can still label the data as stale.
func (c *Client) FetchQuota(ctx context.Context) (usage.Quota, error) {
	c.quotaMu.Lock()
	defer c.quotaMu.Unlock()

	now := time.Now
	if c.quotaNow != nil {
		now = c.quotaNow
	}
	if c.quotaCache != nil && now().Sub(c.quotaCache.FetchedAt) < c.quotaTTL {
		return *c.quotaCache, nil
	}

	quota, err := c.fetchQuota(ctx, now())
	if err != nil {
		if c.quotaCache != nil {
			stale := *c.quotaCache
			stale.Stale = true
			stale.Error = err.Error()
			return stale, nil
		}
		return usage.Quota{}, err
	}
	c.quotaCache = &quota
	return quota, nil
}

func (c *Client) fetchQuota(ctx context.Context, fetchedAt time.Time) (usage.Quota, error) {
	cookieHeader, authUser := c.quotaSession()
	if strings.TrimSpace(cookieHeader) == "" {
		return usage.Quota{}, errors.New("gemini web cookies are not configured")
	}
	endpoint := geminiAccountURL(EndpointUsage, authUser)

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return usage.Quota{}, ctx.Err()
			case <-time.After(400 * time.Millisecond):
			}
			// The previous attempt may have refreshed __Secure-1PSIDTS.
			cookieHeader, _ = c.quotaSession()
		}
		quota, err := c.fetchQuotaOnce(ctx, endpoint, cookieHeader, fetchedAt)
		if err == nil {
			return quota, nil
		}
		lastErr = err
	}
	return usage.Quota{}, lastErr
}

func (c *Client) fetchQuotaOnce(ctx context.Context, endpoint, cookieHeader string, fetchedAt time.Time) (usage.Quota, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return usage.Quota{}, err
	}
	request.Header.Set("User-Agent", DefaultHeaders["User-Agent"])
	request.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	request.Header.Set("Cookie", cookieHeader)

	response, err := quotaHTTPClient.Do(request)
	if err != nil {
		return usage.Quota{}, fmt.Errorf("could not reach gemini web usage page: %w", err)
	}
	defer response.Body.Close()
	// A page load can rotate __Secure-1PSIDTS just like a generation request.
	// Keep the live session in sync so the next generation does not send the
	// cookie Google just replaced.
	c.adoptResponseCookies(cookieHeader, response.Cookies())

	body, err := io.ReadAll(io.LimitReader(response.Body, quotaPageLimit))
	if err != nil {
		return usage.Quota{}, fmt.Errorf("could not read gemini web usage page: %w", err)
	}
	if signedOutPage(response.Request.URL, string(body)) {
		return usage.Quota{}, errors.New("gemini web session is signed out")
	}
	if response.StatusCode != http.StatusOK {
		return usage.Quota{}, fmt.Errorf("gemini web usage page returned HTTP %d", response.StatusCode)
	}
	quota, err := usage.ParseQuotaPage(body, fetchedAt)
	if err != nil {
		return usage.Quota{}, fmt.Errorf("gemini web usage page: %w", err)
	}
	return quota, nil
}

func (c *Client) quotaSession() (string, string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	header := strings.TrimSpace(c.cookieHeader)
	if header == "" {
		header = strings.TrimSpace(c.configuredCookieHeader)
	}
	return header, c.authUser
}
