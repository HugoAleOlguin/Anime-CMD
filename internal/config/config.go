package config

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	Version   = "2.0.0"
	UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
)

var (
	// Shared pooled HTTP clients for connection reuse (HTTP/2 + keep-alive).
	SecureClient = &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     30 * time.Second,
			ForceAttemptHTTP2:   true,
		},
	}

	InsecureClient = &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     30 * time.Second,
			TLSClientConfig:     &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // fallback solo para CDNs con certs vencidos
		},
	}
)

func AnimeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	dir := filepath.Join(home, ".anime")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func HistoryPath() string {
	return filepath.Join(AnimeDir(), "history.json")
}

func MPVLogPath() string {
	return filepath.Join(AnimeDir(), "mpv_run.log")
}

func isTLSError(err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "x509") ||
		strings.Contains(low, "tls") ||
		strings.Contains(low, "certificate") ||
		strings.Contains(low, "handshake")
}

// FetchHTML performs a pooled HTTP GET with timeout and resilient TLS fallback.
func FetchHTML(ctx context.Context, rawURL string, timeout time.Duration, referer string) string {
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return ""
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	doReq := func(client *http.Client) (string, error) {
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", UserAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		req.Header.Set("Accept-Language", "es-ES,es;q=0.9")
		if referer != "" {
			req.Header.Set("Referer", referer)
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 400 {
			return "", nil
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		if err != nil {
			return "", err
		}
		return string(body), nil
	}

	html, err := doReq(SecureClient)
	if err != nil && isTLSError(err) {
		html, _ = doReq(InsecureClient)
	}
	return html
}

// PostForm performs a pooled HTTP POST x-www-form-urlencoded with resilient TLS fallback.
func PostForm(ctx context.Context, rawURL string, data url.Values, timeout time.Duration, referer string) string {
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return ""
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	encoded := data.Encode()
	doReq := func(client *http.Client) (string, error) {
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, rawURL, strings.NewReader(encoded))
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", UserAgent)
		req.Header.Set("Accept", "*/*")
		req.Header.Set("Accept-Language", "es-ES,es;q=0.9")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		if referer != "" {
			req.Header.Set("Referer", referer)
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 400 {
			return "", nil
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
		if err != nil {
			return "", err
		}
		return string(body), nil
	}

	res, err := doReq(SecureClient)
	if err != nil && isTLSError(err) {
		res, _ = doReq(InsecureClient)
	}
	return res
}
