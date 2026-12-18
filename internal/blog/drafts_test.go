package blog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDraftsAreExportedButHiddenFromIndexSearchAndSitemap(t *testing.T) {
	testdataFS := os.DirFS("testdata")
	b, err := NewBlog(testdataFS, testdataFS, testdataFS, testdataFS)
	if err != nil {
		t.Fatalf("NewBlog: %v", err)
	}

	if err := b.LoadPosts(); err != nil {
		t.Fatalf("LoadPosts: %v", err)
	}

	distDir := t.TempDir()
	b.Export(distDir)

	// Draft page is generated and labeled
	draftHTMLPath := filepath.Join(distDir, "draft", "secret-draft", "index.html")
	draftHTML, err := os.ReadFile(draftHTMLPath)
	if err != nil {
		t.Fatalf("expected draft page at %s: %v", draftHTMLPath, err)
	}
	html := string(draftHTML)
	if !strings.Contains(html, "Draft") {
		t.Errorf("draft page missing Draft label")
	}
	if !strings.Contains(html, "noindex") {
		t.Errorf("draft page missing noindex robots meta")
	}
	if !strings.Contains(html, "Secret Draft") && !strings.Contains(html, "Draft Body") {
		t.Errorf("draft page missing draft content")
	}

	// Homepage must not list the draft
	homeHTML, err := os.ReadFile(filepath.Join(distDir, "index.html"))
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	if strings.Contains(string(homeHTML), "Secret Draft") || strings.Contains(string(homeHTML), "secret-draft") {
		t.Errorf("homepage must not list drafts")
	}

	// Search index must not include the draft
	searchIndex, err := os.ReadFile(filepath.Join(distDir, "search-index.json"))
	if err != nil {
		t.Fatalf("read search-index.json: %v", err)
	}
	if strings.Contains(string(searchIndex), "secret-draft") || strings.Contains(string(searchIndex), "Secret Draft") {
		t.Errorf("search index must not include drafts")
	}

	// Sitemap must not include draft URLs
	sitemap, err := os.ReadFile(filepath.Join(distDir, "sitemap.xml"))
	if err != nil {
		t.Fatalf("read sitemap.xml: %v", err)
	}
	if strings.Contains(string(sitemap), "/draft/") || strings.Contains(string(sitemap), "secret-draft") {
		t.Errorf("sitemap must not include drafts")
	}

	// Published post still exported
	if _, err := os.ReadFile(filepath.Join(distDir, "post", "published-post", "index.html")); err != nil {
		t.Fatalf("expected published post export: %v", err)
	}
}
