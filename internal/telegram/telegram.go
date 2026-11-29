// Package telegram sends messages through the Telegram Bot API.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const apiURL = "https://api.telegram.org"

// Client sends messages to one chat through the Bot API.
type Client struct {
	client  *http.Client
	baseURL string
	token   string
	chatID  string
}

// New returns a client for the given bot token and chat.
func New(client *http.Client, token, chatID string) *Client {
	return &Client{client: client, baseURL: apiURL, token: token, chatID: chatID}
}

// Send posts text to the configured chat.
//
// Errors never contain the bot token: it is part of the request URL, and
// *url.Error would otherwise print it.
func (c *Client) Send(ctx context.Context, text string) error {
	payload, err := json.Marshal(map[string]string{"chat_id": c.chatID, "text": text})
	if err != nil {
		return fmt.Errorf("encode message: %w", err)
	}

	endpoint := c.baseURL + "/bot" + c.token + "/sendMessage"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return errors.New("telegram: build request")
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		if urlErr, ok := errors.AsType[*url.Error](err); ok {
			err = urlErr.Err // drop the URL, which contains the token
		}
		return fmt.Errorf("telegram: send message: %w", err)
	}
	// Closing a fully read response body has no actionable error.
	defer func() { _ = resp.Body.Close() }()

	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("telegram: read response: %w", err)
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("telegram: unexpected response (status %s)", resp.Status)
	}
	if !result.OK {
		return fmt.Errorf("telegram: %s (status %s)", result.Description, resp.Status)
	}
	return nil
}
