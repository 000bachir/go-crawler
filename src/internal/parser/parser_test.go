package parser

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

const testBaseURl = "https://example.com"

// GLOBAL VARIABLE
var p = NewGoqueryParser()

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

func TestIsexcludedExtension_NonExcludedReturnsFalse(t *testing.T) {
	p.ExcludeExtension(".pdf")
	if p.isExcludeExtension("https://example.com/page.html") {
		t.Error("expected .html to not be excluded")
	}
}

func TestIsexcludedExtension_QueryStringNotIncludedInExtension(t *testing.T) {
	p.ExcludeExtension(".pdf")
	if p.isExcludeExtension("/file.html?q=tracking") {
		t.Error("query string should not affect the extension detection ; expected to fail")
	}
}

func TestIsexcludedExtension_NoExtensionReturnsFalse(t *testing.T) {
	p.ExcludeExtension(".pdf")
	if p.isExcludeExtension("https://example.com/about") {
		t.Error("url with no extension should not be excluded")
	}
}

func TestExcludedExtension_MultipleCallsAccumulate(t *testing.T) {
	p.ExcludeExtension(".pdf")
	p.ExcludeExtension(".zip")
	if !p.isExcludeExtension("/file.pdf") {
		t.Error("expected .pdf to remain excluded after a second call")
	}
	if !p.isExcludeExtension("/archibe.zip") {
		t.Error("expected .zip to be excluded after a second call")
	}
}

func TestExcludedExtension_MultipleExtensionInOneCall(t *testing.T) {
	var extensionExp = []string{"/a.pdf", "/b.zip", "/c.png"}
	p.ExcludeExtension(".pdf", ".zip", ".png")
	for _, href := range extensionExp {
		if !p.isExcludeExtension(href) {
			t.Errorf("expected %q to be excluded", href)
		}
	}
}

// ── parse ───────────────────────────────────────────────────────
func TestParse_ExtractAnchorLink(t *testing.T) {
	body := `<html><body>
		<a href="https://example.com/page1">one</a>
		<a href="https://example.com/page2">two</a>
	</body></html>`
	links, err := p.Parse(testBaseURl, strings.NewReader(body))
	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if !containsURL(links, "https://example.com/page1") {
		t.Error("expected page1 in results")
	}

	if !containsURL(links, "https://example.com/page2") {
		t.Error("expected page2 in results")
	}
}

func TestParse_ResolveRelativeLinks(t *testing.T) {
	body := `<html><body>  <a href="/about">About</a>  </body></html>`
	links, err := p.Parse(testBaseURl, strings.NewReader(body))
	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if !containsURL(links, "https://example.com/about") {
		t.Errorf("expected /about to resolve to https://example.com/about , got %v", links)
	}
}

func TestParse_SkipsAnchorTagsWithouthref(t *testing.T) {
	body := `<html><body>  <a name="section">Anchor without href tag</a>  </body></html>`
	links, err := p.Parse(testBaseURl, strings.NewReader(body))
	if err != nil {
		t.Fatalf("Unexpected error %v", err)
	}
	if len(links) != 0 {
		t.Errorf("expected zero links , got %d : %v", len(links), links)
	}
}

func TestParse_IncludesCanonicalLinksTags(t *testing.T) {
	body := `<html><head>
		<link rel="canonical" href="https://example.com/canonical-page"/>
	</head><body></body></html>`

	links, err := p.Parse(testBaseURl, strings.NewReader(body))
	if err != nil {
		t.Fatalf("unexpected error : %v ", err)
	}

	if !containsURL(links, "https://example.com/canonical-page") {
		t.Errorf("expected canonical link in results , got %v", links)
	}
}

func TestParse_SkipsNonCanonicalLinkTags(t *testing.T) {
	body := `<html><head>
		<link rel="stylesheet" href="https://example.com/style.css"/>
		<link rel="icon"       href="https://example.com/favicon.ico"/>
		<link rel="preload"    href="https://example.com/font.woff2"/>
	</head><body></body></html>`

	links, err := p.Parse(testBaseURl, strings.NewReader(body))
	if err != nil {
		t.Fatalf("Unexpected error %v", err)
	}
	if len(links) != 0 {
		t.Errorf("expected 0 links from non canonical <link> tags , got %d : %v", len(links), links)
	}
}
