// Command blogsync authenticates with GoBlog via IndieAuth PKCE and syncs local
// Markdown posts (and relative images) two-way through GoBlog's Micropub API.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const defaultStateFile = ".blogsync.json"

type syncState struct {
	BlogURL string            `json:"blog_url"`
	Token   string            `json:"token"`
	Posts   map[string]string `json:"posts,omitempty"` // relative file path -> remote canonical post URL
	Media   map[string]string `json:"media,omitempty"` // sha256(file) -> remote media URL
}

func loadState(statePath string) (*syncState, error) {
	st := &syncState{
		Posts: map[string]string{},
		Media: map[string]string{},
	}
	data, err := os.ReadFile(statePath)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return st, nil
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, err
	}
	if st.Posts == nil {
		st.Posts = map[string]string{}
	}
	if st.Media == nil {
		st.Media = map[string]string{}
	}
	return st, nil
}

func saveState(statePath string, st *syncState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(statePath, append(data, '\n'), 0o600)
}

func normalizeOriginURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return trimmed
	}
	return u.Scheme + "://" + u.Host
}

func resolveCredentials(flagURL, flagToken string, st *syncState) (string, string, error) {
	blogURL := strings.TrimSpace(flagURL)
	if blogURL == "" {
		blogURL = strings.TrimSpace(os.Getenv("BLOG_URL"))
	}
	if blogURL == "" {
		blogURL = strings.TrimSpace(st.BlogURL)
	}
	blogURL = normalizeOriginURL(blogURL)

	token := strings.TrimSpace(flagToken)
	if token == "" {
		token = strings.TrimSpace(os.Getenv("BLOG_TOKEN"))
	}
	if token == "" {
		token = strings.TrimSpace(st.Token)
	}

	if blogURL == "" {
		return "", token, errors.New("missing blog URL: pass --url, set BLOG_URL, or run `blogsync auth` first")
	}
	if token == "" {
		return blogURL, "", errors.New("missing token: pass --token, set BLOG_TOKEN, or run `blogsync auth` first")
	}
	return blogURL, token, nil
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "auth":
		if err := runAuth(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "auth error: %v\n", err)
			os.Exit(1)
		}
	case "push":
		if err := runPush(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "push error: %v\n", err)
			os.Exit(1)
		}
	case "pull":
		if err := runPull(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "pull error: %v\n", err)
			os.Exit(1)
		}
	default:
		printUsage()
		os.Exit(2)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `Usage:
  blogsync auth [--url https://phatpham.work] [--state .blogsync.json]
  blogsync push [--url https://phatpham.work] [--token TOKEN] [--dry-run] <file-or-dir>...
  blogsync pull [--url https://phatpham.work] [--token TOKEN] <post-url> <output.md>
`)
}

// --- IndieAuth PKCE Login ---

func generateVerifier() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	verifier := base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func runAuth(args []string) error {
	fs := flag.NewFlagSet("auth", flag.ContinueOnError)
	blogURL := fs.String("url", os.Getenv("BLOG_URL"), "GoBlog base URL (e.g. https://phatpham.work)")
	port := fs.Int("port", 8914, "Local callback port for IndieAuth PKCE")
	stateFile := fs.String("state", defaultStateFile, "Path to state file")
	manual := fs.Bool("manual", false, "Paste callback URL manually instead of waiting on local HTTP callback")
	if err := fs.Parse(args); err != nil {
		return err
	}

	baseURL := normalizeOriginURL(*blogURL)
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}

	verifier, challenge, err := generateVerifier()
	if err != nil {
		return err
	}
	stateBytes := make([]byte, 16)
	_, _ = rand.Read(stateBytes)
	expectedState := hex.EncodeToString(stateBytes)

	clientID := fmt.Sprintf("http://127.0.0.1:%d/", *port)
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/callback", *port)
	scopes := "create update delete undelete media read"

	authQuery := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {scopes},
		"state":                 {expectedState},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	authURL := baseURL + "/oauth/authorize?" + authQuery.Encode()

	var authCode string
	if *manual {
		fmt.Printf("1. Open this URL in your browser and approve access:\n\n   %s\n\n", authURL)
		fmt.Print("2. Paste the redirected callback URL (or `code` value): ")
		reader := bufio.NewReader(os.Stdin)
		line, err := reader.ReadString('\n')
		if err != nil {
			return err
		}
		authCode, err = extractCodeFromInput(strings.TrimSpace(line), expectedState)
		if err != nil {
			return err
		}
	} else {
		codeCh := make(chan string, 1)
		errCh := make(chan error, 1)

		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
		if err != nil {
			return fmt.Errorf("listen on 127.0.0.1:%d failed (try --manual): %w", *port, err)
		}
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, "<!doctype html><title>blogsync</title><p>blogsync IndieAuth client</p>")
		})
		mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("state") != expectedState {
				http.Error(w, "state mismatch", http.StatusBadRequest)
				errCh <- errors.New("OAuth state mismatch")
				return
			}
			code := r.URL.Query().Get("code")
			if code == "" {
				http.Error(w, "missing code", http.StatusBadRequest)
				errCh <- errors.New("missing authorization code")
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, "<!doctype html><html><body style='font-family:system-ui;max-width:36rem;margin:3rem auto'><h2>blogsync authorized</h2><p>You can close this tab and return to your terminal.</p></body></html>")
			codeCh <- code
		})
		srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
		go func() { _ = srv.Serve(ln) }()
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = srv.Shutdown(ctx)
		}()

		fmt.Printf("Open this URL in your browser, log in to GoBlog, and approve access:\n\n  %s\n\nWaiting for callback on %s ...\n", authURL, redirectURI)
		select {
		case authCode = <-codeCh:
		case err := <-errCh:
			return err
		case <-time.After(5 * time.Minute):
			return errors.New("timed out waiting for browser authorization (use --manual on headless setups)")
		}
	}

	token, err := exchangeCodeForToken(http.DefaultClient, baseURL, authCode, clientID, redirectURI, verifier)
	if err != nil {
		return err
	}

	st, err := loadState(*stateFile)
	if err != nil {
		return err
	}
	st.BlogURL = baseURL
	st.Token = token
	if err := saveState(*stateFile, st); err != nil {
		return err
	}

	fmt.Printf("Saved Micropub token for %s to %s\n", baseURL, *stateFile)
	return nil
}

func extractCodeFromInput(input, expectedState string) (string, error) {
	if strings.HasPrefix(input, "http://") || strings.HasPrefix(input, "https://") {
		u, err := url.Parse(input)
		if err != nil {
			return "", err
		}
		if st := u.Query().Get("state"); st != "" && st != expectedState {
			return "", errors.New("OAuth state mismatch")
		}
		code := u.Query().Get("code")
		if code == "" {
			return "", errors.New("no `code` query parameter in callback URL")
		}
		return code, nil
	}
	if input == "" {
		return "", errors.New("empty authorization code")
	}
	return input, nil
}

func exchangeCodeForToken(client *http.Client, baseURL, code, clientID, redirectURI, verifier string) (string, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {clientID},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("token endpoint returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if parsed.AccessToken == "" {
		return "", errors.New("token response did not contain access_token")
	}
	return parsed.AccessToken, nil
}

// --- Frontmatter & Markdown Image Rewriting ---

type frontMatterInfo struct {
	Blog           string
	Slug           string
	Section        string
	Path           string
	Status         string
	Visibility     string
	TranslationKey string
	RemoteURL      string
}

// parseFrontMatter extracts key scalar fields from a leading YAML frontmatter block (`---`).
func parseFrontMatter(markdown string) frontMatterInfo {
	normalized := strings.ReplaceAll(markdown, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	var info frontMatterInfo
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return info
	}
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "---" {
			break
		}
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(lines[i], " ") || strings.HasPrefix(lines[i], "\t") {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		switch key {
		case "blog":
			info.Blog = val
		case "slug":
			info.Slug = val
		case "section":
			info.Section = val
		case "path":
			info.Path = val
		case "status":
			info.Status = val
		case "visibility":
			info.Visibility = val
		case "translationkey":
			info.TranslationKey = val
		case "goblog_url":
			info.RemoteURL = val
		}
	}
	return info
}

func guessCanonicalURL(baseURL, blogPath string, fm frontMatterInfo) string {
	if fm.RemoteURL != "" {
		return fm.RemoteURL
	}
	if fm.Path != "" {
		return baseURL + "/" + strings.TrimLeft(fm.Path, "/")
	}
	prefix := "/" + strings.Trim(strings.TrimSpace(blogPath), "/")
	if prefix == "/" {
		prefix = ""
	}
	if blog := strings.Trim(strings.ToLower(fm.Blog), "/"); blog != "" && blog != "en" {
		prefix += "/" + blog
	}
	if fm.Slug != "" {
		sec := fm.Section
		if sec == "" {
			sec = "posts"
		}
		if sec == "posts" {
			return fmt.Sprintf("%s%s/posts/%s", baseURL, prefix, fm.Slug)
		}
	}
	return ""
}

var mdImageRe = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)(\s+"[^"]*")?\)`)

func uploadAndRewriteLocalImages(client *http.Client, baseURL, token, mdDir, content string, st *syncState, dryRun bool) (string, error) {
	var uploadErr error
	rewritten := mdImageRe.ReplaceAllStringFunc(content, func(match string) string {
		if uploadErr != nil {
			return match
		}
		parts := mdImageRe.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		alt, target, titlePart := parts[1], parts[2], ""
		if len(parts) >= 4 {
			titlePart = parts[3]
		}
		if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "data:") {
			return match
		}
		localPath := filepath.Join(mdDir, filepath.FromSlash(target))
		raw, err := os.ReadFile(localPath)
		if err != nil {
			uploadErr = fmt.Errorf("missing local image %q referenced in markdown: %w", target, err)
			return match
		}
		sum := sha256.Sum256(raw)
		hashHex := hex.EncodeToString(sum[:])
		if cachedURL, ok := st.Media[hashHex]; ok && cachedURL != "" {
			return fmt.Sprintf("![%s](%s%s)", alt, cachedURL, titlePart)
		}
		if dryRun {
			fmt.Printf("  [dry-run] would upload media %s\n", localPath)
			return match
		}
		remoteMediaURL, err := uploadMediaBytes(client, baseURL, token, filepath.Base(localPath), raw)
		if err != nil {
			uploadErr = err
			return match
		}
		st.Media[hashHex] = remoteMediaURL
		return fmt.Sprintf("![%s](%s%s)", alt, remoteMediaURL, titlePart)
	})
	return rewritten, uploadErr
}

func uploadMediaBytes(client *http.Client, baseURL, token, filename string, content []byte) (string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(content); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodPost, baseURL+"/micropub/media", &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("media upload failed (%s): %s", resp.Status, strings.TrimSpace(string(respBody)))
	}
	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == "" {
		return "", errors.New("media endpoint returned no Location header")
	}
	return loc, nil
}

// --- Push & Pull Commands ---

func collectMarkdownFiles(inputs []string) ([]string, error) {
	var files []string
	seen := map[string]bool{}
	for _, in := range inputs {
		info, err := os.Stat(in)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			clean := filepath.Clean(in)
			if !seen[clean] {
				seen[clean] = true
				files = append(files, clean)
			}
			continue
		}
		err = filepath.WalkDir(in, func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") && path != in {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.EqualFold(filepath.Ext(d.Name()), ".md") {
				clean := filepath.Clean(path)
				if !seen[clean] {
					seen[clean] = true
					files = append(files, clean)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	return files, nil
}

func postExistsOnServer(client *http.Client, baseURL, token, postURL string) (bool, error) {
	if postURL == "" {
		return false, nil
	}
	q := url.Values{
		"q":   {"source"},
		"url": {postURL},
	}
	req, err := http.NewRequest(http.MethodGet, baseURL+"/micropub?"+q.Encode(), nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode == http.StatusOK {
		return true, nil
	}
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	return false, fmt.Errorf("source query for %s failed with status %s", postURL, resp.Status)
}

func syncSingleFile(client *http.Client, baseURL, blogPath, token, filePath, stateKey string, st *syncState, dryRun bool) (string, string, error) {
	rawBytes, err := os.ReadFile(filePath)
	if err != nil {
		return "", "", err
	}
	rawMarkdown := string(rawBytes)
	fm := parseFrontMatter(rawMarkdown)

	preparedContent, err := uploadAndRewriteLocalImages(client, baseURL, token, filepath.Dir(filePath), rawMarkdown, st, dryRun)
	if err != nil {
		return "", "", err
	}

	knownURL := st.Posts[stateKey]
	if knownURL == "" {
		knownURL = guessCanonicalURL(baseURL, blogPath, fm)
	}

	exists, err := false, error(nil)
	if !dryRun && knownURL != "" {
		exists, err = postExistsOnServer(client, baseURL, token, knownURL)
		if err != nil {
			return "", "", err
		}
	}

	if dryRun {
		action := "create"
		if knownURL != "" {
			action = "create-or-update (" + knownURL + ")"
		}
		return action, knownURL, nil
	}

	if exists {
		replace := map[string]any{
			"content": []string{preparedContent},
		}
		if fm.Status != "" {
			replace["post-status"] = []string{fm.Status}
		}
		if fm.Visibility != "" {
			replace["visibility"] = []string{fm.Visibility}
		}
		payload := map[string]any{
			"action":  "update",
			"url":     knownURL,
			"replace": replace,
		}
		loc, err := postMicropubJSON(client, baseURL, token, payload)
		if err != nil {
			return "", "", err
		}
		if loc == "" {
			loc = knownURL
		}
		st.Posts[stateKey] = loc
		return "updated", loc, nil
	}

	props := map[string]any{
		"content": []string{preparedContent},
	}
	if fm.Status != "" {
		props["post-status"] = []string{fm.Status}
	}
	if fm.Visibility != "" {
		props["visibility"] = []string{fm.Visibility}
	}
	payload := map[string]any{
		"type":       []string{"h-entry"},
		"properties": props,
	}
	loc, err := postMicropubJSON(client, baseURL, token, payload)
	if err != nil {
		return "", "", err
	}
	if loc != "" {
		st.Posts[stateKey] = loc
	}
	return "created", loc, nil
}

func postMicropubJSON(client *http.Client, baseURL, token string, payload map[string]any) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/micropub", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("micropub error (%s): %s", resp.Status, strings.TrimSpace(string(respBody)))
	}
	return strings.TrimSpace(resp.Header.Get("Location")), nil
}

func runPush(args []string) error {
	fs := flag.NewFlagSet("push", flag.ContinueOnError)
	flagURL := fs.String("url", "", "GoBlog base URL")
	flagBlogPath := fs.String("blog-path", "/blog", "Blog subpath configured in GoBlog (e.g. /blog)")
	flagToken := fs.String("token", "", "Micropub Bearer token")
	stateFile := fs.String("state", defaultStateFile, "Path to state file")
	dryRun := fs.Bool("dry-run", false, "Preview actions without mutating remote server")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return errors.New("specify at least one markdown file or directory to push")
	}

	st, err := loadState(*stateFile)
	if err != nil {
		return err
	}
	baseURL, token, err := resolveCredentials(*flagURL, *flagToken, st)
	if err != nil && !*dryRun {
		return err
	}
	if baseURL == "" {
		baseURL = "https://phatpham.work"
	}

	files, err := collectMarkdownFiles(fs.Args())
	if err != nil {
		return err
	}
	if len(files) == 0 {
		fmt.Println("No Markdown files found.")
		return nil
	}

	cwd, _ := os.Getwd()
	client := &http.Client{Timeout: 30 * time.Second}
	for _, f := range files {
		abs, err := filepath.Abs(f)
		if err != nil {
			abs = f
		}
		stateKey := filepath.ToSlash(f)
		if rel, err := filepath.Rel(cwd, abs); err == nil {
			stateKey = filepath.ToSlash(rel)
		}
		action, remoteURL, err := syncSingleFile(client, baseURL, *flagBlogPath, token, f, stateKey, st, *dryRun)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		fmt.Printf("[%s] %s -> %s\n", action, f, remoteURL)
	}

	if !*dryRun {
		if err := saveState(*stateFile, st); err != nil {
			return err
		}
	}
	return nil
}

func runPull(args []string) error {
	fs := flag.NewFlagSet("pull", flag.ContinueOnError)
	flagURL := fs.String("url", "", "GoBlog base URL")
	flagToken := fs.String("token", "", "Micropub Bearer token")
	stateFile := fs.String("state", defaultStateFile, "Path to state file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return errors.New("usage: blogsync pull <post-url> <output.md>")
	}
	postURL, outPath := fs.Arg(0), fs.Arg(1)

	st, err := loadState(*stateFile)
	if err != nil {
		return err
	}
	baseURL, token, err := resolveCredentials(*flagURL, *flagToken, st)
	if err != nil {
		return err
	}

	q := url.Values{"q": {"source"}, "url": {postURL}}
	req, err := http.NewRequest(http.MethodGet, baseURL+"/micropub?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("pull failed (%s): %s", resp.Status, strings.TrimSpace(string(body)))
	}

	md, err := mf2JSONToMarkdown(body, postURL)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(outPath, []byte(md), 0o644); err != nil {
		return err
	}
	fmt.Printf("[pulled] %s -> %s\n", postURL, outPath)
	return nil
}

func mf2JSONToMarkdown(rawJSON []byte, postURL string) (string, error) {
	var doc struct {
		Properties map[string][]any `json:"properties"`
	}
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return "", err
	}
	firstStr := func(key string) string {
		vals := doc.Properties[key]
		if len(vals) == 0 {
			return ""
		}
		s, _ := vals[0].(string)
		return s
	}

	rawContent := firstStr("content")
	if strings.HasPrefix(strings.TrimSpace(rawContent), "---") {
		out := strings.ReplaceAll(rawContent, "\r\n", "\n")
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		return out, nil
	}

	var b strings.Builder
	b.WriteString("---\n")
	if title := firstStr("name"); title != "" {
		b.WriteString(fmt.Sprintf("title: %q\n", title))
	}
	if slug := firstStr("mp-slug"); slug != "" {
		b.WriteString(fmt.Sprintf("slug: %s\n", slug))
	}
	if status := firstStr("post-status"); status != "" {
		b.WriteString(fmt.Sprintf("status: %s\n", status))
	}
	if vis := firstStr("visibility"); vis != "" {
		b.WriteString(fmt.Sprintf("visibility: %s\n", vis))
	}
	if pub := firstStr("published"); pub != "" {
		b.WriteString(fmt.Sprintf("published: %s\n", pub))
	}
	if cats := doc.Properties["category"]; len(cats) > 0 {
		b.WriteString("tags:\n")
		for _, c := range cats {
			if s, ok := c.(string); ok && s != "" {
				b.WriteString("  - " + s + "\n")
			}
		}
	}
	b.WriteString(fmt.Sprintf("goblog_url: %s\n", postURL))
	b.WriteString("---\n\n")
	content := strings.TrimLeft(firstStr("content"), "\n")
	b.WriteString(content)
	if !strings.HasSuffix(content, "\n") {
		b.WriteString("\n")
	}
	_ = mime.TypeByExtension(".md")
	return b.String(), nil
}
