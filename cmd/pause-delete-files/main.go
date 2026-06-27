package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	deleteFilesURL = "https://pause.perl.org/pause/authenquery?ACTION=delete_files"

	fileInputName    = "pause99_delete_files_FILE"
	deleteButton     = "SUBMIT_pause99_delete_files_delete"
	defaultUserAgent = "pause-delete-files"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) > 1 {
		return fmt.Errorf("usage: pause-delete-files [delete-files.txt]")
	}

	username := os.Getenv("PAUSE_USERNAME")
	password := os.Getenv("PAUSE_PASSWORD")
	if username == "" || password == "" {
		return fmt.Errorf("set both PAUSE_USERNAME and PAUSE_PASSWORD")
	}

	client := &pauseClient{
		username: username,
		password: password,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}

	page, err := client.getDeleteFilesPage(ctx)
	if err != nil {
		return err
	}

	parser := &deleteFormParser{}

	if len(args) == 0 {
		files, err := parser.parseFiles(bytes.NewReader(page))
		if err != nil {
			return err
		}
		for _, file := range files {
			if _, err := fmt.Fprintln(stdout, file.tsv()); err != nil {
				return err
			}
		}
		return nil
	}

	files, err := readDeleteList(args[0])
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("no files to delete")
	}

	form, err := parser.parseDeleteForm(bytes.NewReader(page))
	if err != nil {
		return err
	}
	if missing := form.missingFiles(files); len(missing) > 0 {
		return fmt.Errorf("files not found in PAUSE delete form: %s", strings.Join(missing, ", "))
	}
	if err := confirmDelete(stdin, stderr, len(files)); err != nil {
		return err
	}
	if err := client.deleteFiles(ctx, form, files); err != nil {
		return err
	}

	_, err = fmt.Fprintf(stderr, "deleted %d files\n", len(files))
	return err
}

func readDeleteList(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	var files []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, _, _ := strings.Cut(line, "\t")
		name = strings.TrimSpace(name)
		if name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		files = append(files, name)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return files, nil
}

func confirmDelete(r io.Reader, w io.Writer, n int) error {
	if _, err := fmt.Fprintf(w, "Are you sure to delete %d files? ", n); err != nil {
		return err
	}

	scanner := bufio.NewScanner(r)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return err
		}
		return errors.New("delete canceled")
	}

	answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
	if answer != "y" && answer != "yes" {
		return errors.New("delete canceled")
	}
	return nil
}

type pauseClient struct {
	username   string
	password   string
	httpClient *http.Client
}

func (c *pauseClient) getDeleteFilesPage(ctx context.Context) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, deleteFilesURL, nil)
	if err != nil {
		return nil, err
	}
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", deleteFilesURL, resp.Status)
	}

	return io.ReadAll(resp.Body)
}

func (c *pauseClient) deleteFiles(ctx context.Context, form *deleteForm, files []string) error {
	values := url.Values{}
	for key, vals := range form.values {
		for _, val := range vals {
			values.Add(key, val)
		}
	}
	for _, file := range files {
		values.Add(fileInputName, file)
	}
	values.Set(deleteButton, form.submitValue)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, form.action, strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s", req.Method, req.URL, resp.Status)
	}
	return nil
}

func (c *pauseClient) setAuth(req *http.Request) {
	req.SetBasicAuth(c.username, c.password)
	req.Header.Set("User-Agent", defaultUserAgent)
}

type deleteForm struct {
	action      string
	files       []listedFile
	values      url.Values
	submitValue string
}

func (f *deleteForm) missingFiles(files []string) []string {
	found := map[string]bool{}
	for _, file := range f.files {
		found[file.name] = true
	}

	seenMissing := map[string]bool{}
	var missing []string
	for _, file := range files {
		if found[file] || seenMissing[file] {
			continue
		}
		missing = append(missing, file)
		seenMissing[file] = true
	}
	return missing
}

type listedFile struct {
	name     string
	modified string
	indexed  string
}

func (f *listedFile) tsv() string {
	return strings.Join([]string{f.name, f.modified, f.indexed}, "\t")
}

type deleteFormParser struct{}

func (p *deleteFormParser) parseFiles(r io.Reader) ([]listedFile, error) {
	root, err := html.Parse(r)
	if err != nil {
		return nil, err
	}

	var files []listedFile
	p.walk(root, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "input" || p.attr(n, "name") != fileInputName {
			return
		}
		file := p.listedFile(n)
		if file.name != "" {
			files = append(files, file)
		}
	})
	slices.SortFunc(files, func(a, b listedFile) int {
		return strings.Compare(a.name, b.name)
	})
	return slices.CompactFunc(files, func(a, b listedFile) bool {
		return a.name == b.name
	}), nil
}

func (p *deleteFormParser) parseDeleteForm(r io.Reader) (*deleteForm, error) {
	root, err := html.Parse(r)
	if err != nil {
		return nil, err
	}

	formNode := p.findForm(root)
	if formNode == nil {
		return nil, fmt.Errorf("could not find form containing %s", fileInputName)
	}

	action := p.attr(formNode, "action")
	if action == "" {
		action = deleteFilesURL
	} else {
		base, err := url.Parse(deleteFilesURL)
		if err != nil {
			return nil, err
		}
		ref, err := url.Parse(action)
		if err != nil {
			return nil, err
		}
		action = base.ResolveReference(ref).String()
	}

	form := &deleteForm{
		action:      action,
		values:      url.Values{},
		submitValue: "Delete",
	}
	p.walk(formNode, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "input" {
			return
		}
		name := p.attr(n, "name")
		if name == deleteButton {
			form.submitValue = p.attr(n, "value")
			return
		}
		if name == fileInputName {
			file := p.listedFile(n)
			if file.name != "" {
				form.files = append(form.files, file)
			}
			return
		}
		if name == "" {
			return
		}
		switch strings.ToLower(p.attr(n, "type")) {
		case "checkbox", "radio", "submit", "button", "image", "file":
			return
		}
		form.values.Add(name, p.attr(n, "value"))
	})
	slices.SortFunc(form.files, func(a, b listedFile) int {
		return strings.Compare(a.name, b.name)
	})
	form.files = slices.CompactFunc(form.files, func(a, b listedFile) bool {
		return a.name == b.name
	})

	return form, nil
}

func (p *deleteFormParser) listedFile(input *html.Node) listedFile {
	row := p.ancestor(input, "tr")
	fileCell := p.elementByClass(row, "file")
	indexed := "NA"
	if p.hasClass(fileCell, "indexed") {
		indexed = "indexed"
	}

	return listedFile{
		name:     p.attr(input, "value"),
		modified: p.modified(row),
		indexed:  indexed,
	}
}

func (p *deleteFormParser) findForm(root *html.Node) *html.Node {
	var found *html.Node
	p.walk(root, func(n *html.Node) {
		if found != nil || n.Type != html.ElementNode || n.Data != "form" {
			return
		}
		hasFileInput := false
		p.walk(n, func(child *html.Node) {
			if child.Type == html.ElementNode && child.Data == "input" && p.attr(child, "name") == fileInputName {
				hasFileInput = true
			}
		})
		if hasFileInput {
			found = n
		}
	})
	return found
}

func (p *deleteFormParser) ancestor(n *html.Node, name string) *html.Node {
	for n = n.Parent; n != nil; n = n.Parent {
		if n.Type == html.ElementNode && n.Data == name {
			return n
		}
	}
	return nil
}

func (p *deleteFormParser) textByClass(root *html.Node, class string) string {
	element := p.elementByClass(root, class)
	if element == nil {
		return ""
	}
	return p.text(element)
}

func (p *deleteFormParser) elementByClass(root *html.Node, class string) *html.Node {
	if root == nil {
		return nil
	}

	var element *html.Node
	p.walk(root, func(n *html.Node) {
		if element != nil || n.Type != html.ElementNode || !p.hasClass(n, class) {
			return
		}
		element = n
	})
	return element
}

func (p *deleteFormParser) modified(row *html.Node) string {
	value := p.textByClass(row, "modified")
	if value == "" {
		return ""
	}
	t, err := time.Parse(time.RFC1123, value)
	if err != nil {
		return value
	}
	return t.UTC().Format(time.RFC3339)
}

func (p *deleteFormParser) walk(n *html.Node, f func(*html.Node)) {
	f(n)
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		p.walk(child, f)
	}
}

func (p *deleteFormParser) attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func (p *deleteFormParser) hasClass(n *html.Node, class string) bool {
	if n == nil {
		return false
	}
	for _, got := range strings.Fields(p.attr(n, "class")) {
		if got == class {
			return true
		}
	}
	return false
}

func (p *deleteFormParser) text(n *html.Node) string {
	var fields []string
	p.walk(n, func(n *html.Node) {
		if n.Type == html.TextNode {
			fields = append(fields, strings.Fields(n.Data)...)
		}
	})
	return strings.Join(fields, " ")
}
