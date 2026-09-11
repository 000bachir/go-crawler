package parser

import (
	"errors"
	"net/url"
	"testing"
)

const testBaseURl = "https://example.com"

func containsURL(links []*url.URL, target string) bool {
	for _, l := range links {
		if l.String() == target {
			return true
		}
	}
	return false
}

type ErrorReader struct{}

func (ErrorReader) Read(_ []byte) (int, error) {
	return 0, errors.New("simulated read error")
}

func TestResolveRelativeURL_AbsoluteURL(t *testing.T) {
	got, ok := resolveRelativeURL(testBaseURl, "https://other.com/page")
	if !ok {
		t.Fatal("expected ok=true for an absolute url")
	}
	if got.String() != "https://other.com/page" {
		t.Errorf("expected https://other.com/page , got %s", got)
	}
}

func TestResolveRelativeUrl_RelativePath(t *testing.T) {
	got, ok := resolveRelativeURL(testBaseURl, "/about")
	if !ok {
		t.Fatal("expected ok=true for a relative path ")
	}
	if got.String() != "https://example.com/about" {
		t.Errorf("expected https://example.com/about , got %s", got)
	}
}

func TestResolveRelativeUrl_FragementStripped(t *testing.T) {
	got, ok := resolveRelativeURL(testBaseURl, "https://example.com/page#section")
	if !ok {
		t.Fatal("expected ok=true")
	}
	if got.Fragment != "" {
		t.Errorf("expected fragment to be stripped got: %q", got.Fragment)
	}
	if got.String() != "https://example.com/page" {
		t.Errorf("expected https://example.com/page , got %s", got)
	}

}

func TestResolveRelativeUrl_NonHTTPSschemeRejected(t *testing.T) {
	cases := []string{
		"mailto:user@example.com",
		"javascript:void(0)",
		"tel:+123456789",
		"ftp://example.com/file",
	}
	for _, raw := range cases {
		_, ok := resolveRelativeURL(testBaseURl, raw)
		if ok {
			t.Errorf("expected ok=false for %q , got true", raw)
		}
	}
}

func TestResolveRelativeUrl_ProtocolRelativeInheritsScheme(t *testing.T) {
	got, ok := resolveRelativeURL(testBaseURl, "//cdn.example.com/scripts.js")
	if !ok {
		t.Fatal("expected ok=true for a protocol-relative url")
	}
	if got.Scheme != "https" {
		t.Errorf("expected scheme 'https' inherited from base , got %q", got.Scheme)
	}
	if got.Host != "cdn.example.com" {
		t.Errorf("expected host , got %q", got.Host)
	}
}

func TestResolveRelativeUrl_Unparseableref(t *testing.T) {
	_, ok := resolveRelativeURL(testBaseURl, "://bad-ref")

	if ok {
		t.Errorf("expected ok=false for unparseable ref url ")
	}

}

// ── isExcludedExtension ───────────────────────────────────────────────────────

func TestIsexcludedExtension_excludedReturnsTrue(t *testing.T) {
	p := NewGoqueryParser()
	p.ExcludeExtension(".pdf", ".zip")
	cases := []string{
		"https://example.com/doc.pdf",
		"/archive.zip",
	}
	for _, href := range cases {
		if !p.ExcludeExtension(href) {
			t.Errorf("expected %q to be excluded ", href)
		}
	}
}
