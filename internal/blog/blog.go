package blog

import (
	"bytes"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"html/template"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	mathjax "github.com/litao91/goldmark-mathjax"
	"github.com/tdewolff/minify/v2"
	"github.com/tdewolff/minify/v2/css"
	mhtml "github.com/tdewolff/minify/v2/html"
	"github.com/tdewolff/minify/v2/js"
	mjson "github.com/tdewolff/minify/v2/json"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	ghml "github.com/yuin/goldmark/renderer/html"
	"gopkg.in/yaml.v3"
)

type Post struct {
	ID          string
	Title       string
	Date        time.Time
	Tags        []string
	Content     string
	HTMLContent template.HTML
	Slug        string
	IsDraft     bool
}

type Config struct {
	BlogName          string `yaml:"blog_name"`
	Introduction      string `yaml:"introduction"` // markdown source
	IntroductionHTML  template.HTML
	IntroductionMeta  string // plain text for meta / Open Graph tags
	BaseURL           string `yaml:"base_url"`
	LinkedInURL       string `yaml:"linkedin_url"`
	GitHubURL         string `yaml:"github_url"`
}

type InvertedIndex struct {
	mu    sync.RWMutex
	index map[string][]string // map[word][]postIDs
}

type Blog struct {
	posts         map[string]*Post
	postList      []*Post
	drafts        map[string]*Post
	draftList     []*Post
	templates     *template.Template
	markdown      goldmark.Markdown
	invertedIndex *InvertedIndex
	Config        Config
	templatesFS   fs.FS
	staticFS      fs.FS
	blogFS        fs.FS
	draftsFS      fs.FS
	minifier      *minify.M
}

func NewBlog(templatesFS, staticFS, blogFS, draftsFS fs.FS) (*Blog, error) {
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			highlighting.NewHighlighting(
				highlighting.WithStyle("monokai"),
			),
			mathjax.MathJax,
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			ghml.WithHardWraps(),
			ghml.WithXHTML(),
		),
	)

	templates, err := template.ParseFS(templatesFS, "templates/*.html")
	if err != nil {
		log.Printf("Warning: Error loading templates: %v", err)
	}

	m := minify.New()
	m.AddFunc("text/css", css.Minify)
	m.AddFunc("text/html", mhtml.Minify)
	m.AddFunc("text/javascript", js.Minify)
	m.AddFunc("application/json", mjson.Minify)

	b := &Blog{
		posts:         make(map[string]*Post),
		postList:      make([]*Post, 0),
		drafts:        make(map[string]*Post),
		draftList:     make([]*Post, 0),
		templates:     templates,
		markdown:      md,
		invertedIndex: &InvertedIndex{index: make(map[string][]string)},
		Config:        loadConfig(),
		templatesFS:   templatesFS,
		staticFS:      staticFS,
		blogFS:        blogFS,
		draftsFS:      draftsFS,
		minifier:      m,
	}

	html, meta, err := b.renderIntroduction(b.Config.Introduction)
	if err != nil {
		log.Printf("Warning: Could not render introduction markdown: %v", err)
		b.Config.IntroductionHTML = template.HTML("<p>" + stdhtml.EscapeString(b.Config.Introduction) + "</p>")
		b.Config.IntroductionMeta = b.Config.Introduction
	} else {
		b.Config.IntroductionHTML = html
		b.Config.IntroductionMeta = meta
	}

	return b, nil
}

func (b *Blog) renderIntroduction(md string) (template.HTML, string, error) {
	var buf bytes.Buffer
	if err := b.markdown.Convert([]byte(md), &buf); err != nil {
		return "", "", err
	}
	html := buf.String()
	return template.HTML(html), plainTextFromHTML(html), nil
}

func plainTextFromHTML(rawHTML string) string {
	re := regexp.MustCompile(`(?s)<[^>]*>`)
	text := re.ReplaceAllString(rawHTML, " ")
	text = stdhtml.UnescapeString(text)
	text = regexp.MustCompile(`\s+`).ReplaceAllString(text, " ")
	text = strings.TrimSpace(text)
	if len(text) > 200 {
		short := text[:197]
		if i := strings.LastIndex(short, " "); i > 120 {
			short = short[:i]
		}
		text = strings.TrimSpace(short) + "..."
	}
	return text
}


func loadConfig() Config {
	file, err := os.ReadFile("config.yaml")
	if err != nil {
		log.Printf("Warning: Could not read config.yaml, using defaults: %v", err)
		return Config{
			BlogName:     "Cenk Corapci",
			Introduction: "Hello 👋. I'm Cenk. A data engineer living in the Netherlands.",
			BaseURL:      "https://cenkcorapci.com",
			LinkedInURL:  "https://linkedin.com/in/cenkcorapci",
		}
	}

	var config Config
	if err := yaml.Unmarshal(file, &config); err != nil {
		log.Printf("Warning: Could not parse config.yaml, using defaults: %v", err)
		return Config{
			BlogName:     "Cenk Corapci",
			Introduction: "Hello 👋. I'm Cenk. A data engineer living in the Netherlands.",
			BaseURL:      "https://cenkcorapci.com",
			LinkedInURL:  "https://linkedin.com/in/cenkcorapci",
		}
	}

	if config.BaseURL == "" {
		config.BaseURL = "https://cenkcorapci.com"
	}
	if config.LinkedInURL == "" {
		config.LinkedInURL = "https://linkedin.com/in/cenkcorapci"
	}
	if config.GitHubURL == "" {
		config.GitHubURL = "https://github.com/cenkcorapci/my-blog"
	}
	return config
}

func (b *Blog) LoadPosts() error {
	if err := b.loadMarkdownDir(b.blogFS, "blog", false); err != nil {
		return fmt.Errorf("failed to read blog directory: %w", err)
	}
	if err := b.loadMarkdownDir(b.draftsFS, "drafts", true); err != nil {
		// Missing drafts folder is fine (e.g. empty embed or optional dir)
		if !os.IsNotExist(err) && !isNotExistFS(err) {
			return fmt.Errorf("failed to read drafts directory: %w", err)
		}
	}

	sort.Slice(b.postList, func(i, j int) bool {
		return b.postList[i].Date.After(b.postList[j].Date)
	})
	sort.Slice(b.draftList, func(i, j int) bool {
		return b.draftList[i].Date.After(b.draftList[j].Date)
	})

	b.buildInvertedIndex()
	return nil
}

func isNotExistFS(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "file does not exist") ||
		strings.Contains(err.Error(), "no such file") ||
		strings.Contains(err.Error(), "cannot find the file"))
}

func (b *Blog) loadMarkdownDir(fsys fs.FS, dir string, isDraft bool) error {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}

		path := dir + "/" + entry.Name()
		content, err := fs.ReadFile(fsys, path)
		if err != nil {
			log.Printf("Error reading file %s: %v", path, err)
			continue
		}

		post, err := b.parsePost(entry.Name(), string(content))
		if err != nil {
			log.Printf("Error parsing post %s: %v", entry.Name(), err)
			continue
		}
		post.IsDraft = isDraft

		if isDraft {
			b.drafts[post.ID] = post
			b.draftList = append(b.draftList, post)
		} else {
			b.posts[post.ID] = post
			b.postList = append(b.postList, post)
		}
	}
	return nil
}

func (b *Blog) parsePost(filename, content string) (*Post, error) {
	parts := strings.SplitN(content, "---", 3)
	if len(parts) < 3 {
		return nil, fmt.Errorf("invalid frontmatter")
	}

	frontmatter := parts[1]
	markdownContent := strings.TrimSpace(parts[2])

	var title string
	var date time.Time
	var tags []string
	for _, line := range strings.Split(frontmatter, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "title:") {
			title = strings.TrimSpace(strings.TrimPrefix(line, "title:"))
		} else if strings.HasPrefix(line, "date:") {
			dateStr := strings.TrimSpace(strings.TrimPrefix(line, "date:"))
			var err error
			date, err = time.Parse("2006-01-02", dateStr)
			if err != nil {
				date = time.Now()
			}
		} else if strings.HasPrefix(line, "tags:") {
			tagsStr := strings.TrimSpace(strings.TrimPrefix(line, "tags:"))
			tagList := strings.Split(tagsStr, ",")
			for _, t := range tagList {
				tags = append(tags, strings.TrimSpace(t))
			}
		}
	}

	var buf bytes.Buffer
	if err := b.markdown.Convert([]byte(markdownContent), &buf); err != nil {
		return nil, fmt.Errorf("failed to convert markdown: %w", err)
	}

	slug := strings.TrimSuffix(filename, ".md")

	return &Post{
		ID:          slug,
		Title:       title,
		Date:        date,
		Tags:        tags,
		Content:     markdownContent,
		HTMLContent: template.HTML(buf.String()),
		Slug:        slug,
	}, nil
}

func (b *Blog) buildInvertedIndex() {
	b.invertedIndex.mu.Lock()
	defer b.invertedIndex.mu.Unlock()

	b.invertedIndex.index = make(map[string][]string)

	for _, post := range b.posts {
		words := tokenize(post.Title + " " + post.Content)
		for _, word := range words {
			word = strings.ToLower(word)
			if !contains(b.invertedIndex.index[word], post.ID) {
				b.invertedIndex.index[word] = append(b.invertedIndex.index[word], post.ID)
			}
		}
	}
}

func tokenize(text string) []string {
	re := regexp.MustCompile(`[a-zA-Z0-9]+`)
	return re.FindAllString(text, -1)
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func (b *Blog) Export(distDir string) {
	os.RemoveAll(distDir)
	os.MkdirAll(distDir, 0755)

	exportHTML := func(filename string, templateName string, data interface{}) {
		var buf bytes.Buffer
		_ = b.templates.ExecuteTemplate(&buf, templateName, data)
		minified, _ := b.minifier.Bytes("text/html", buf.Bytes())
		_ = os.WriteFile(filepath.Join(distDir, filename), minified, 0644)
	}

	// Export Home
	data := map[string]interface{}{
		"Title":      "Home",
		"Posts":      b.postList,
		"Config":     b.Config,
		"StaticMode": true,
	}
	exportHTML("index.html", "index.html", data)

	// Export Search Page
	os.MkdirAll(filepath.Join(distDir, "search"), 0755)
	searchData := map[string]interface{}{
		"Title":      "Search Results",
		"Query":      "",
		"Posts":      nil,
		"Config":     b.Config,
		"StaticMode": true,
	}
	exportHTML("search/index.html", "search.html", searchData)

	// Export Posts
	os.MkdirAll(filepath.Join(distDir, "post"), 0755)
	for slug, post := range b.posts {
		os.MkdirAll(filepath.Join(distDir, "post", slug), 0755)
		postData := map[string]interface{}{
			"Title":      post.Title,
			"Post":       post,
			"Config":     b.Config,
			"StaticMode": true,
			"IsDraft":    false,
		}
		exportHTML("post/"+slug+"/index.html", "post.html", postData)
	}

	// Export Drafts (direct URL only — not listed, searched, or sitemapped)
	os.MkdirAll(filepath.Join(distDir, "draft"), 0755)
	for slug, post := range b.drafts {
		os.MkdirAll(filepath.Join(distDir, "draft", slug), 0755)
		postData := map[string]interface{}{
			"Title":      post.Title,
			"Post":       post,
			"Config":     b.Config,
			"StaticMode": true,
			"IsDraft":    true,
		}
		exportHTML("draft/"+slug+"/index.html", "post.html", postData)
	}

	// Export Static Files
	os.MkdirAll(filepath.Join(distDir, "static"), 0755)
	entries, _ := fs.ReadDir(b.staticFS, "static")
	for _, entry := range entries {
		path := "static/" + entry.Name()
		data, _ := fs.ReadFile(b.staticFS, path)

		var minified []byte
		ext := filepath.Ext(entry.Name())
		switch ext {
		case ".css":
			minified, _ = b.minifier.Bytes("text/css", data)
		case ".js":
			minified, _ = b.minifier.Bytes("text/javascript", data)
		default:
			minified = data
		}
		os.WriteFile(filepath.Join(distDir, "static", entry.Name()), minified, 0644)
	}

	// Export Search Index
	var indexPosts []struct {
		ID    string   `json:"id"`
		Title string   `json:"title"`
		Date  string   `json:"date"`
		Tags  []string `json:"tags"`
		Slug  string   `json:"slug"`
	}
	for _, post := range b.postList {
		tags := post.Tags
		if tags == nil {
			tags = []string{}
		}
		indexPosts = append(indexPosts, struct {
			ID    string   `json:"id"`
			Title string   `json:"title"`
			Date  string   `json:"date"`
			Tags  []string `json:"tags"`
			Slug  string   `json:"slug"`
		}{
			ID:    post.ID,
			Title: post.Title,
			Date:  post.Date.Format("2006-01-02"),
			Tags:  tags,
			Slug:  post.Slug,
		})
	}

	b.invertedIndex.mu.RLock()
	invertedIndex := make(map[string][]string)
	for word, ids := range b.invertedIndex.index {
		invertedIndex[word] = ids
	}
	b.invertedIndex.mu.RUnlock()

	searchIndex := map[string]interface{}{
		"posts":         indexPosts,
		"invertedIndex": invertedIndex,
	}

	jsonData, _ := json.Marshal(searchIndex) // Minified JSON
	os.WriteFile(filepath.Join(distDir, "search-index.json"), jsonData, 0644)

	// Generate robots.txt (drafts are link-only; keep crawlers out)
	robotsContent := fmt.Sprintf("User-agent: *\nAllow: /\nDisallow: /draft/\nSitemap: %s/sitemap.xml\n", b.Config.BaseURL)
	os.WriteFile(filepath.Join(distDir, "robots.txt"), []byte(robotsContent), 0644)

	// Generate sitemap.xml
	var sitemap bytes.Buffer
	sitemap.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	sitemap.WriteString("\n")
	sitemap.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	sitemap.WriteString("\n")

	// Home page
	sitemap.WriteString(fmt.Sprintf("\t<url><loc>%s/</loc><changefreq>weekly</changefreq><priority>1.0</priority></url>\n", b.Config.BaseURL))

	// Search page
	sitemap.WriteString(fmt.Sprintf("\t<url><loc>%s/search/</loc><changefreq>monthly</changefreq><priority>0.3</priority></url>\n", b.Config.BaseURL))

	// Posts
	for _, post := range b.postList {
		sitemap.WriteString(fmt.Sprintf("\t<url><loc>%s/post/%s/</loc><lastmod>%s</lastmod><changefreq>monthly</changefreq><priority>0.8</priority></url>\n",
			b.Config.BaseURL, post.Slug, post.Date.Format("2006-01-02")))
	}

	sitemap.WriteString(`</urlset>`)
	os.WriteFile(filepath.Join(distDir, "sitemap.xml"), sitemap.Bytes(), 0644)

	fmt.Printf("Successfully generated optimized static site with SEO assets in ./%s\n", distDir)
}
