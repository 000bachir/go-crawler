package parser

import (
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// GoqueryParser extracts URLs from HTML documents.
// It can exclude URLs with specific file extensions.
type GoqueryParser struct {
	excludeExtension map[string]bool
}

// NewGoqueryParser creates a new parser with an empty list of excluded extensions.
func NewGoqueryParser() *GoqueryParser {
	return &GoqueryParser{
		excludeExtension: make(map[string]bool),
	}
}

// ExcludeExtension adds file extensions that should be ignored during link extraction.
// Example: ExcludeExtension(".pdf", ".zip") skips URLs ending in .pdf or .zip.
// The function returns true to indicate the extensions have been added.
func (p *GoqueryParser) ExcludeExtension(exts ...string) bool {
	for _, extension := range exts {
		// Normalize the extension to lowercase and ensure it starts with a dot.
		extension = strings.ToLower(strings.TrimSpace(extension))
		extension = strings.TrimPrefix(extension, ".")

		if extension != "" {
			p.excludeExtension["."+extension] = true
		}
	}

	return true
}

// Parse reads HTML from the provided reader and extracts URLs from it.
// It resolves relative URLs against baseURL and returns the resulting URLs.
// An error is returned if the HTML document cannot be parsed.
func (p *GoqueryParser) Parse(baseURL string, reader io.Reader) ([]*url.URL, error) {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}

	return p.ExtractLinks(doc, baseURL), nil
}

// ExtractLinks finds all <a> and <link> elements in the HTML document.
// It extracts supported href attributes, skips excluded file extensions,
// resolves relative URLs against baseURL, and returns valid HTTP/HTTPS URLs.
func (p *GoqueryParser) ExtractLinks(doc *goquery.Document, baseURL string) []*url.URL {
	var links []*url.URL

	// Find all anchor elements and link elements in the document.
	elements := doc.Find("a, link")

	for i := 0; i < elements.Length(); i++ {
		element := elements.Eq(i)

		// Extract the href attribute according to the element's type.
		href, ok := p.HrefFromElement(element)
		if !ok {
			continue
		}

		// Resolve relative URLs into absolute URLs.
		link, ok := resolveRelativeURL(baseURL, href)
		if !ok {
			continue
		}

		// Add the resolved URL to the results.
		links = append(links, link)
	}

	return links
}

// HrefFromElement determines how to extract a URL from an HTML element.
// Anchor elements are handled by HrefFromAnchor.
// Link elements are handled by HrefFromLinkTag.
// Unsupported elements are ignored.
func (p *GoqueryParser) HrefFromElement(s *goquery.Selection) (string, bool) {
	switch goquery.NodeName(s) {
	case "a":
		return p.HrefFromAnchor(s)
	case "link":
		return p.HrefFromLinkTag(s)
	default:
		return "", false
	}
}

// HrefFromAnchor extracts the href attribute from an <a> element.
// It returns false if href is missing, empty, or has an excluded extension.
func (p *GoqueryParser) HrefFromAnchor(s *goquery.Selection) (string, bool) {
	href, exists := s.Attr("href")
	if !exists || href == "" {
		return "", false
	}

	// Skip URLs whose file extensions have been excluded.
	if p.isExcludeExtension(href) {
		return "", false
	}

	return href, true
}

// HrefFromLinkTag extracts the href attribute from a canonical <link> element.
// It ignores link elements that do not declare rel="canonical".
// It also skips missing href attributes and excluded file extensions.
func (p *GoqueryParser) HrefFromLinkTag(s *goquery.Selection) (string, bool) {
	// Read the rel attribute. It must be "rel", not "ref".
	rel, exists := s.Attr("rel")
	if !exists {
		return "", false
	}

	// The rel attribute can contain multiple space-separated values.
	isCanonical := false
	for _, value := range strings.Fields(rel) {
		if strings.EqualFold(value, "canonical") {
			isCanonical = true
			break
		}
	}

	if !isCanonical {
		return "", false
	}

	// Get the URL from the href attribute.
	href, exists := s.Attr("href")
	if !exists || href == "" {
		return "", false
	}

	// Ignore URLs with excluded file extensions.
	if p.isExcludeExtension(href) {
		return "", false
	}

	return href, true
}

// isExcludeExtension checks whether a URL has an excluded file extension.
// For example, if ".pdf" is excluded, "https://example.com/file.pdf"
// will be skipped.
func (p *GoqueryParser) isExcludeExtension(href string) bool {
	u, err := url.Parse(href)
	if err != nil {
		return false
	}

	// Extract the file extension from the URL path and normalize its case.
	extension := strings.ToLower(path.Ext(u.Path))

	return p.excludeExtension[extension]
}

// resolveRelativeURL resolves a URL reference against a base URL.
// It returns false if either URL cannot be parsed or the resolved URL
// does not use HTTP or HTTPS.
// It also removes URL fragments because fragments do not identify
// separate web resources.
func resolveRelativeURL(baseRaw, refRaw string) (*url.URL, bool) {
	base, err := url.Parse(baseRaw)
	if err != nil {
		return nil, false
	}

	ref, err := url.Parse(refRaw)
	if err != nil {
		return nil, false
	}

	// Resolve relative references such as "/about" against the base URL.
	resolved := base.ResolveReference(ref)

	// Only allow standard web URLs.
	if resolved.Scheme != "http" && resolved.Scheme != "https" {
		return nil, false
	}

	// Remove fragments such as "#section1".
	resolved.Fragment = ""

	return resolved, true
}
