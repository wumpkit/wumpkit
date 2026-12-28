package wumpkit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequester_DoRequest_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bot test_token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-Audit-Log-Reason") != "test reason" {
			http.Error(w, "bad reason", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"123","username":"wumpkit_bot"}`))
	}))
	defer ts.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL

	req := newRequester("test_token", cfg, slog.Default())
	body, err := req.DoRequest(context.Background(), Request{
		Method: http.MethodGet,
		URL:    "/users/@me",
		Reason: "test reason",
	})
	require.NoError(t, err)
	defer body.Close()

	data, err := io.ReadAll(body)
	require.NoError(t, err)

	var u User
	err = json.Unmarshal(data, &u)
	require.NoError(t, err)
	assert.Equal(t, Snowflake(123), u.ID)
	assert.Equal(t, "wumpkit_bot", u.Username)
}

func TestRequester_NonRetryableError(t *testing.T) {
	var attempts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":10003,"message":"Unknown Channel"}`))
	}))
	defer ts.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL
	cfg.MaxRetries = 3

	req := newRequester("test_token", cfg, slog.Default())
	_, err := req.DoRequest(context.Background(), Request{
		Method: http.MethodGet,
		URL:    "/channels/999",
	})

	require.Error(t, err)
	assert.Equal(t, int32(1), attempts.Load(), "non-retryable errors (404) must not be retried")
	assert.False(t, errors.Is(err, ErrMaxRetriesExceeded))
	assert.Contains(t, err.Error(), "404")
	assert.Contains(t, err.Error(), "Unknown Channel")
}

func TestRequester_RetryableStatus_ExceedsRetries(t *testing.T) {
	var attempts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":0,"message":"Internal Server Error"}`))
	}))
	defer ts.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL
	cfg.MaxRetries = 2

	req := newRequester("test_token", cfg, slog.Default())
	_, err := req.DoRequest(context.Background(), Request{
		Method: http.MethodGet,
		URL:    "/guilds/123",
	})

	require.Error(t, err)
	assert.Equal(t, int32(3), attempts.Load(), "initial attempt (1) + 2 retries = 3 total attempts")
	assert.True(
		t,
		errors.Is(err, ErrMaxRetriesExceeded),
		"must return sentinel ErrMaxRetriesExceeded",
	)
}

func TestRequester_RateLimit_RetriesAndSucceeds(t *testing.T) {
	var attempts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := attempts.Add(1)
		if count == 1 {
			w.Header().Set("Retry-After", "0.05")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"message":"You are being rate limited."}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer ts.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL
	cfg.MaxRetries = 3

	req := newRequester("test_token", cfg, slog.Default())
	body, err := req.DoRequest(context.Background(), Request{
		Method: http.MethodGet,
		URL:    "/gateway",
	})

	require.NoError(t, err)
	defer body.Close()
	assert.Equal(t, int32(2), attempts.Load())
}

func TestRequester_ContextCancelled_AbortsImmediately(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer ts.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // pre-cancel context

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL
	cfg.MaxRetries = 3

	req := newRequester("test_token", cfg, slog.Default())
	_, err := req.DoRequest(ctx, Request{
		Method: http.MethodGet,
		URL:    "/guilds/123",
	})

	require.ErrorIs(t, err, context.Canceled)
}

func TestComputeBackoff_Jitter(t *testing.T) {
	for attempt := range 5 {
		b := computeBackoff(attempt, 50*time.Millisecond, 2*time.Second)
		assert.GreaterOrEqual(t, b, 25*time.Millisecond)
		assert.LessOrEqual(t, b, 2*time.Second)
	}
}

func TestRequester_Retry429And5xxExhaustion(t *testing.T) {
	var attempts429 atomic.Int32
	ts429 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts429.Add(1) == 1 {
			w.Header().Set("Retry-After", "0.02")
			w.Header().Set("X-RateLimit-Scope", "user")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"retry_after":0.02}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer ts429.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts429.URL
	cfg.MaxRetries = 2
	req := newRequester("token", cfg, slog.New(slog.DiscardHandler))

	body, err := req.DoRequest(
		context.Background(),
		Request{Method: http.MethodGet, URL: "/users/@me"},
	)
	require.NoError(t, err)
	_ = body.Close()
	assert.Equal(t, int32(2), attempts429.Load())

	ts500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"message":"upstream down"}`))
	}))
	defer ts500.Close()

	cfg500 := DefaultRequesterConfig()
	cfg500.BaseURL = ts500.URL
	cfg500.MaxRetries = 1
	req500 := newRequester("token", cfg500, slog.New(slog.DiscardHandler))
	_, err = req500.DoRequest(
		context.Background(),
		Request{Method: http.MethodGet, URL: "/users/@me"},
	)
	require.ErrorIs(t, err, ErrMaxRetriesExceeded)
	var restErr *DiscordRestError
	require.ErrorAs(t, err, &restErr)
	assert.Equal(t, http.StatusBadGateway, restErr.StatusCode)
}

func TestRequester_UTF8AuditReasonAndNegativeMaxRetries(t *testing.T) {
	var gotReason atomic.Value
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotReason.Store(r.Header.Get("X-Audit-Log-Reason"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer ts.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL
	cfg.MaxRetries = -1
	req := newRequester("token", cfg, slog.New(slog.DiscardHandler))

	body, err := req.DoRequest(context.Background(), Request{
		Method: http.MethodPost,
		URL:    "/channels/1/messages",
		Reason: "cleanup \u2713",
	})
	require.NoError(t, err)
	_ = body.Close()
	assert.Equal(t, "cleanup%20%E2%9C%93", gotReason.Load())
}

func TestDefaultUserAgent(t *testing.T) {
	assert.Contains(t, defaultUserAgent, "DiscordBot (https://github.com/wumpkit/wumpkit, ")
	assert.NotEmpty(t, libraryVersion())
}

func TestRequester_RetryAfterInfDoesNotOverflowOrSpin(t *testing.T) {
	var attempts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.Header().Set("Retry-After", "+Inf")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"message":"rate limited","retry_after":0.02}`))
	}))
	defer ts.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL
	cfg.MaxRetries = 1
	req := newRequester("token", cfg, slog.New(slog.DiscardHandler))

	start := time.Now()
	_, err := req.DoRequest(context.Background(), Request{
		Method: http.MethodGet,
		URL:    "/channels/1/messages",
	})
	elapsed := time.Since(start)

	require.ErrorIs(t, err, ErrMaxRetriesExceeded)
	assert.Equal(t, int32(2), attempts.Load())
	assert.GreaterOrEqual(t, elapsed, 20*time.Millisecond)
	assert.Less(t, elapsed, 2*time.Second)

	d, ok := parseRetryAfterSeconds(1e20)
	assert.True(t, ok)
	assert.Equal(t, maxRetryAfter, d)
}

func TestRequester_GlobalTrueJSONSetsGlobalLock(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"message":"global","retry_after":0.15,"global":true}`))
	}))
	defer ts.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL
	cfg.MaxRetries = 0
	req := newRequester("token", cfg, slog.New(slog.DiscardHandler))

	_, err := req.DoRequest(context.Background(), Request{
		Method: http.MethodGet,
		URL:    "/guilds/123",
	})
	require.ErrorIs(t, err, ErrMaxRetriesExceeded)

	globalLock := req.rateLimitStore.GetGlobalLock()
	assert.True(t, globalLock.After(time.Now()), "JSON global:true 429 must set global lock")
}

func TestRequester_NonIdempotentPOSTNotRetriedOn503(t *testing.T) {
	var attempts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"message":"unavailable"}`))
	}))
	defer ts.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL
	cfg.MaxRetries = 3
	req := newRequester("token", cfg, slog.New(slog.DiscardHandler))

	_, err := req.DoRequest(context.Background(), Request{
		Method: http.MethodPost,
		URL:    "/channels/1/messages",
		Body:   []byte(`{"content":"hi"}`),
	})
	require.Error(t, err)
	assert.Equal(t, int32(1), attempts.Load(), "POST must not be retried on 503")
	assert.False(t, errors.Is(err, ErrMaxRetriesExceeded))
}

func TestEncodeAuditLogReason_EscapesPercentAndTruncates(t *testing.T) {
	assert.Equal(t, "100%25%20done", encodeAuditLogReason("100% done"))

	long := strings.Repeat("a", 600)
	assert.Len(t, encodeAuditLogReason(long), 512)
}

func TestAttachmentIDZeroMarshals(t *testing.T) {
	raw, err := json.Marshal(Attachment{ID: 0, Filename: "a.png"})
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"id":"0"`)
}

type trackingCloser struct {
	io.Reader
	closed atomic.Bool
}

func (c *trackingCloser) Close() error {
	c.closed.Store(true)
	return nil
}

func TestRequester_DoMultipartClosesReaderAndMergesDescription(t *testing.T) {
	var gotPayload atomic.Value
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseMultipartForm(1<<20))
		gotPayload.Store(r.FormValue("payload_json"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer ts.Close()

	cfg := DefaultRequesterConfig()
	cfg.BaseURL = ts.URL
	req := newRequester("token", cfg, slog.New(slog.DiscardHandler))

	reader := &trackingCloser{Reader: strings.NewReader("hello")}
	body, err := req.DoMultipartRequest(context.Background(), MultipartRequest{
		Method:      http.MethodPost,
		URL:         "/channels/1/messages",
		PayloadJSON: []byte(`{"content":"pic"}`),
		Files: []File{{
			Name:        "hello.txt",
			Description: "alt text",
			Reader:      reader,
		}},
	})
	require.NoError(t, err)
	_ = body.Close()
	assert.True(
		t,
		reader.closed.Load(),
		"DoMultipartRequest must close file readers implementing io.Closer",
	)

	payloadStr, _ := gotPayload.Load().(string)
	assert.Contains(t, payloadStr, `"description":"alt text"`)
}
