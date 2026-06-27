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
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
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

	if len(args) == 0 {
		files, err := parseFiles(bytes.NewReader(page))
		if err != nil {
			return err
		}
		for _, file := range files {
			if _, err := fmt.Fprintln(stdout, file); err != nil {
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

	form, err := parseDeleteForm(bytes.NewReader(page))
	if err != nil {
		return err
	}
	if err := client.deleteFiles(ctx, form, files); err != nil {
		return err
	}

	_, err = fmt.Fprintf(stderr, "deleted %d files\n", len(files))
	return err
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

func (c *pauseClient) deleteFiles(ctx context.Context, form deleteForm, files []string) error {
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

	if form.method == "" {
		form.method = http.MethodGet
	}

	var req *http.Request
	var err error
	switch strings.ToUpper(form.method) {
	case http.MethodPost:
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, form.action, strings.NewReader(values.Encode()))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	case http.MethodGet:
		u, parseErr := url.Parse(form.action)
		if parseErr != nil {
			return parseErr
		}
		query := u.Query()
		for key, vals := range values {
			for _, val := range vals {
				query.Add(key, val)
			}
		}
		u.RawQuery = query.Encode()
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	default:
		return fmt.Errorf("unsupported form method %q", form.method)
	}
	if err != nil {
		return err
	}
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

func readDeleteList(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	var files []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		files = append(files, fields[0])
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return files, nil
}

type deleteForm struct {
	action      string
	method      string
	values      url.Values
	submitValue string
}

func parseFiles(r io.Reader) ([]string, error) {
	root, err := html.Parse(r)
	if err != nil {
		return nil, err
	}

	var files []string
	walk(root, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "input" || attr(n, "name") != fileInputName {
			return
		}
		value := attr(n, "value")
		if value != "" {
			files = append(files, value)
		}
	})
	slices.Sort(files)
	return slices.Compact(files), nil
}

func parseDeleteForm(r io.Reader) (deleteForm, error) {
	root, err := html.Parse(r)
	if err != nil {
		return deleteForm{}, err
	}

	formNode := findForm(root)
	if formNode == nil {
		return deleteForm{}, fmt.Errorf("could not find form containing %s", fileInputName)
	}

	action := attr(formNode, "action")
	if action == "" {
		action = deleteFilesURL
	} else {
		base, err := url.Parse(deleteFilesURL)
		if err != nil {
			return deleteForm{}, err
		}
		ref, err := url.Parse(action)
		if err != nil {
			return deleteForm{}, err
		}
		action = base.ResolveReference(ref).String()
	}

	form := deleteForm{
		action:      action,
		method:      strings.ToUpper(attr(formNode, "method")),
		values:      url.Values{},
		submitValue: "Delete",
	}
	walk(formNode, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "input" {
			return
		}
		name := attr(n, "name")
		if name == deleteButton {
			form.submitValue = attr(n, "value")
			return
		}
		if name == "" || name == fileInputName {
			return
		}
		switch strings.ToLower(attr(n, "type")) {
		case "checkbox", "radio", "submit", "button", "image", "file":
			return
		}
		form.values.Add(name, attr(n, "value"))
	})

	return form, nil
}

func findForm(root *html.Node) *html.Node {
	var found *html.Node
	walk(root, func(n *html.Node) {
		if found != nil || n.Type != html.ElementNode || n.Data != "form" {
			return
		}
		hasFileInput := false
		walk(n, func(child *html.Node) {
			if child.Type == html.ElementNode && child.Data == "input" && attr(child, "name") == fileInputName {
				hasFileInput = true
			}
		})
		if hasFileInput {
			found = n
		}
	})
	return found
}

func walk(n *html.Node, f func(*html.Node)) {
	f(n)
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		walk(child, f)
	}
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
