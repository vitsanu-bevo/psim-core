// Package authclient provides a minimal HTTP client for the auth microservice.
// Only what psim-core needs: list users by role for incident auto-assignment.
package authclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

type UserSummary struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	Status      string `json:"status"`
}

type Client struct {
	baseURL    string
	appCode    string
	adminUser  string
	adminPass  string
	httpClient *http.Client

	mu    sync.RWMutex
	token string
	tokAt time.Time
}

func New(baseURL, appCode, adminUser, adminPass string) *Client {
	return &Client{
		baseURL:   baseURL,
		appCode:   appCode,
		adminUser: adminUser,
		adminPass: adminPass,
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

// UsersWithRole returns active psim-app users that have the given role code.
// Results are cached by the caller via round_robin index — no cache here.
func (c *Client) UsersWithRole(ctx context.Context, roleCode string) ([]UserSummary, error) {
	tok, err := c.getToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("auth token: %w", err)
	}

	url := fmt.Sprintf("%s/api/v1/users?appCode=%s&pageSize=200", c.baseURL, c.appCode)
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("X-App-Code", c.appCode)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("users list: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result struct {
		Data []struct {
			ID          string `json:"id"`
			Username    string `json:"username"`
			DisplayName string `json:"displayName"`
			Email       string `json:"email"`
			Status      string `json:"status"`
			UserRoles   []struct {
				AppCode string `json:"appCode"`
				Role    struct {
					Code string `json:"code"`
				} `json:"role"`
			} `json:"userRoles"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse users: %w", err)
	}

	var out []UserSummary
	for _, u := range result.Data {
		if u.Status != "ACTIVE" {
			continue
		}
		for _, ur := range u.UserRoles {
			if ur.AppCode == c.appCode && ur.Role.Code == roleCode {
				out = append(out, UserSummary{
					ID:          u.ID,
					Username:    u.Username,
					DisplayName: u.DisplayName,
					Email:       u.Email,
					Status:      u.Status,
				})
				break
			}
		}
	}
	return out, nil
}

// ─── Token management ─────────────────────────────────────────────────────────

func (c *Client) getToken(ctx context.Context) (string, error) {
	c.mu.RLock()
	if c.token != "" && time.Since(c.tokAt) < 50*time.Minute {
		tok := c.token
		c.mu.RUnlock()
		return tok, nil
	}
	c.mu.RUnlock()
	return c.refreshToken(ctx)
}

func (c *Client) refreshToken(ctx context.Context) (string, error) {
	body := fmt.Sprintf(`{"username":%q,"password":%q}`, c.adminUser, c.adminPass)
	req, _ := http.NewRequestWithContext(ctx, "POST",
		c.baseURL+"/api/v1/auth/login",
		io.NopCloser(newStringReader(body)),
	)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-App-Code", c.appCode)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || result.AccessToken == "" {
		return "", fmt.Errorf("login failed (status %d)", resp.StatusCode)
	}

	c.mu.Lock()
	c.token = result.AccessToken
	c.tokAt = time.Now()
	c.mu.Unlock()
	return result.AccessToken, nil
}

type stringReader struct{ s string; pos int }
func newStringReader(s string) *stringReader { return &stringReader{s: s} }
func (r *stringReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.s) { return 0, io.EOF }
	n := copy(p, r.s[r.pos:])
	r.pos += n
	return n, nil
}
func (r *stringReader) Close() error { return nil }
