package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// HELPERS :
const sampleHTML = `<!DOCTYPE html>
<html>
  <head><title>Test</title></head>
  <body>
    <h1 class="title">Hello</h1>
    <a href="https://example.com">Link</a>
  </body>
</html>`

func htmlHandler(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body)) // need to learn what this is
	}
}

func statusHandler(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(status)
	}
}

func readAll(t *testing.T, body io.ReadCloser) string {
	t.Helper()
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("reading body : %v", err)
	}
	return string(data)
}

// -- FETCH ------------------------------------------------------------
func TestFetch_ReturnRawBody(t *testing.T) {
	server := httptest.NewServer(htmlHandler(sampleHTML))
	defer server.Close()

	body, err := NewHTTPFetcher().Fetch(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("expected no error : %v", err)
	}
	if got := readAll(t, body); got != sampleHTML {
		t.Errorf("Body mismatch\nwant: %q\n got : %q", sampleHTML, got)
	}
}

func TestFetch_SetsUserAgent(t *testing.T) {
	var gotUserAgent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserAgent = r.Header.Get("User-Agent")
		htmlHandler(sampleHTML)(w, r)
	}))
	defer server.Close()
	body, err := NewHTTPFetcher().Fetch(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("unexpected error : %v", err)
	}
	readAll(t, body)
	if gotUserAgent != "crawlox" {
		t.Errorf("expected User-Agent %q , got %q", "crawlox", gotUserAgent)
	}
}

func TestFetch_Non2xxStatus(t *testing.T) {
	cases := []int{
		http.StatusNotFound,
		http.StatusInternalServerError,
		http.StatusServiceUnavailable,
	}
	for _, status := range cases {
		server := httptest.NewServer(statusHandler(status))
		body, err := NewHTTPFetcher().Fetch(context.Background(), server.URL)
		server.Close()
		if err == nil {
			t.Fatalf("status %d expected an error , got nil", status)
			continue
		}
		if body != nil {
			t.Errorf("status %d : expected nil body on error", status)
		}
		if !strings.Contains(err.Error(), "status code") {
			t.Errorf("status %d: error should mention the status code , got : %v", status, err)
		}
	}
}

func TestFetch_WrongContentType(t *testing.T) {
	cases := []string{
		"application/json", "application/pdf", "image/png", "",
	}
	for _, contentType := range cases {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if contentType != "" {
				w.Header().Set("Content-Type", contentType)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("not html"))
		}))
		_, err := NewHTTPFetcher().Fetch(context.Background(), server.URL)
		defer server.Close()

		if err == nil {
			t.Errorf("content type : expected an error %q , got nil", contentType)
			continue
		}
		if !strings.Contains(err.Error(), "unexpected format") {
			t.Errorf("content-type %q : expected 'unexpected format' in error , got %v", contentType, err)
		}

	}
}

func TestFetch_AcceptsHTMLWithCharset(t *testing.T) {
	server := httptest.NewServer(htmlHandler(sampleHTML))
	defer server.Close()
	body, err := NewHTTPFetcher().Fetch(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("text/html with charset should be accepted , got %v", err)
	}
	readAll(t, body)
}

func TestFetch_ContextTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
		htmlHandler(sampleHTML)(w, r)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := NewHTTPFetcher().Fetch(ctx, server.URL)
	if err == nil {
		t.Fatal("expected a context error , got nil")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected DeadlineExceeded in error chain , got : %v", err)
	}

}

func TestFetch_InvalidURl(t *testing.T) {
	_, err := NewHTTPFetcher().Fetch(context.Background(), "://bad-url")
	if err == nil {
		t.Fatal("expected an error for an invalid URL , got nil")
	}
}

func TestFetch_UnreachableHost(t *testing.T) {
	server := httptest.NewServer(htmlHandler(sampleHTML))
	url := server.URL

	server.Close()
	_, err := NewHTTPFetcher().Fetch(context.Background(), url)
	if err == nil {
		t.Fatal("expected a connection error , got nil")
	}
}

func TestFetch_BodySizeLimit(t *testing.T) {
	const limit int = 5 * 1024 * 1024
	bigBody := strings.Repeat("a", limit+1024*1024)
	server := httptest.NewServer(htmlHandler(bigBody))
	defer server.Close()
	body, err := NewHTTPFetcher().Fetch(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if got := len(readAll(t, body)); got != limit {
		t.Errorf("expected body truncated to %d bytes , got %d", limit, got)
	}

}

func TestFetch_FollowRedirect(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/final", http.StatusFound)
	})
	mux.HandleFunc("/final", htmlHandler(sampleHTML))
	server := httptest.NewServer(mux)
	defer server.Close()
	body, err := NewHTTPFetcher().Fetch(context.Background(), server.URL+"/start")
	if err != nil {
		t.Fatalf("expected redirect to be followed , got : %v", err)
	}
	if got := readAll(t, body); got != sampleHTML {
		t.Errorf("expected final page body , got %q", got)
	}
}

func TestFetch_TooManyRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Path, http.StatusFound)
	}))
	defer server.Close()

	_, err := NewHTTPFetcher().Fetch(context.Background(), server.URL)
	if err == nil {
		t.Fatal("expected a redirect limit error nil")
	}
	if !strings.Contains(err.Error(), "redirects") {
		t.Errorf("expected error to mention redirects , got : %v", err)
	}
}
