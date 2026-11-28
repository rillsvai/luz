package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testToken = "123:secret-token"

func TestTelegram_Send(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		status  int
		reply   string
		wantErr string // substring; empty means success
	}{
		{name: "ok", status: http.StatusOK, reply: `{"ok":true,"result":{}}`},
		{
			name:    "chat not found",
			status:  http.StatusBadRequest,
			reply:   `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`,
			wantErr: "chat not found",
		},
		{
			name:    "not json",
			status:  http.StatusBadGateway,
			reply:   `<html>bad gateway</html>`,
			wantErr: "unexpected response",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var gotPath, gotMethod, gotType string
			var gotBody map[string]string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath, gotMethod, gotType = r.URL.Path, r.Method, r.Header.Get("Content-Type")
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Errorf("decode request body: %v", err)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.reply))
			}))
			t.Cleanup(srv.Close)

			tg := NewTelegram(srv.Client(), testToken, "-100123")
			tg.baseURL = srv.URL

			err := tg.Send(t.Context(), "Привіт 💡")

			if tt.wantErr == "" && err != nil {
				t.Fatalf("Send() error = %v, want nil", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("Send() error = %v, want it to contain %q", err, tt.wantErr)
			}
			if want := "/bot" + testToken + "/sendMessage"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
			if gotMethod != http.MethodPost || gotType != "application/json" {
				t.Errorf("method/type = %s %q, want POST application/json", gotMethod, gotType)
			}
			if gotBody["chat_id"] != "-100123" || gotBody["text"] != "Привіт 💡" {
				t.Errorf("body = %v", gotBody)
			}
		})
	}
}

func TestTelegram_Send_errorHidesToken(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close() // connection refused

	tg := NewTelegram(http.DefaultClient, testToken, "-100123")
	tg.baseURL = srv.URL

	err := tg.Send(t.Context(), "hi")
	if err == nil {
		t.Fatal("Send() error = nil, want connection error")
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Errorf("error leaks the token: %v", err)
	}
}
