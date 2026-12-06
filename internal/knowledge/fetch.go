// Copyright (c) 2026, Glenr Technologies (Pvt) Ltd. (https://glenr.io).
//
// Glenr Technologies (Pvt) Ltd. licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied. See the License for the
// specific language governing permissions and limitations
// under the License.

// Package knowledge fetches the installation's documentation for AI
// answers, and de-identifies solution library entries.
package knowledge

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"path"
	"strings"

	"golang.org/x/net/html"

	"github.com/glenr-technologies/dawnline/internal/store"
)

// Limits keep one bad source from filling the database.
const (
	maxPages    = 500
	maxBody     = 5 << 20  // one page or sitemap
	maxArchive  = 50 << 20 // one archive
	maxDocChars = 100_000
)

// Fetcher downloads knowledge sources.
type Fetcher struct {
	Client *http.Client
}

// Fetch returns the documents of one source.
func (f *Fetcher) Fetch(ctx context.Context, kind, location string) ([]store.Document, error) {
	switch kind {
	case "sitemap":
		urls, err := f.sitemap(ctx, location, 0)
		if err != nil {
			return nil, err
		}
		return f.pages(ctx, urls)
	case "urls":
		return f.pages(ctx, strings.Fields(location))
	case "archive":
		return f.archive(ctx, location)
	}
	return nil, fmt.Errorf("unknown source kind %q", kind)
}

func (f *Fetcher) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "dawnline-knowledge")
	client := *f.Client
	client.CheckRedirect = sameHostRedirect
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(body)) > limit {
		err = fmt.Errorf("GET %s: larger than %d bytes", url, limit)
	}
	return body, err
}

// sitemap reads a sitemap, following one level of sitemap index.
func (f *Fetcher) sitemap(ctx context.Context, url string, depth int) ([]string, error) {
	body, err := f.get(ctx, url, maxBody)
	if err != nil {
		return nil, err
	}
	var doc struct {
		XMLName xml.Name
		Locs    []string `xml:"url>loc"`
		Maps    []string `xml:"sitemap>loc"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("sitemap %s: %w", url, err)
	}
	// Like the sitemap protocol, only follow links on the sitemap's own
	// host. Otherwise whoever edits the sitemap could point the portal at
	// internal addresses and read the answers back through search.
	urls := sameHost(url, doc.Locs)
	if depth == 0 {
		for _, m := range sameHost(url, doc.Maps) {
			more, err := f.sitemap(ctx, strings.TrimSpace(m), 1)
			if err != nil {
				return nil, err
			}
			urls = append(urls, more...)
		}
	}
	return urls, nil
}

// sameHost returns the links that are on base's host.
func sameHost(base string, links []string) []string {
	b, err := neturl.Parse(base)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range links {
		l = strings.TrimSpace(l)
		if u, err := neturl.Parse(l); err == nil && u.Scheme == b.Scheme && u.Host == b.Host {
			out = append(out, l)
		}
	}
	return out
}

// sameHostRedirect stops a source from redirecting the portal to
// another host, such as a cloud metadata address.
func sameHostRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("too many redirects")
	}
	if req.URL.Host != via[0].URL.Host {
		return fmt.Errorf("redirect to another host: %s", req.URL.Host)
	}
	return nil
}

// pages fetches HTML pages. A page that fails is skipped; the source
// fails only when every page does.
func (f *Fetcher) pages(ctx context.Context, urls []string) ([]store.Document, error) {
	if len(urls) > maxPages {
		urls = urls[:maxPages]
	}
	var docs []store.Document
	var lastErr error
	for _, u := range urls {
		u = strings.TrimSpace(u)
		body, err := f.get(ctx, u, maxBody)
		if err != nil {
			lastErr = err
			continue
		}
		title, text := HTMLText(string(body))
		if title == "" {
			title = u
		}
		docs = append(docs, store.Document{URL: u, Title: title, Content: clip(text)})
	}
	if len(docs) == 0 && lastErr != nil {
		return nil, lastErr
	}
	return docs, nil
}

// archive reads the markdown files from a .tar.gz, such as a Git host's
// tarball of a docs repository.
func (f *Fetcher) archive(ctx context.Context, url string) ([]store.Document, error) {
	body, err := f.get(ctx, url, maxArchive)
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("archive %s: %w", url, err)
	}
	tr := tar.NewReader(gz)
	var docs []store.Document
	for len(docs) < maxPages {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("archive %s: %w", url, err)
		}
		ext := strings.ToLower(path.Ext(h.Name))
		if h.Typeflag != tar.TypeReg || (ext != ".md" && ext != ".markdown") {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxBody))
		if err != nil {
			return nil, err
		}
		text := string(data)
		docs = append(docs, store.Document{URL: url + "#" + h.Name, Title: markdownTitle(text, h.Name), Content: clip(text)})
	}
	return docs, nil
}

// markdownTitle returns the first heading, or the file name.
func markdownTitle(text, name string) string {
	for _, line := range strings.Split(text, "\n") {
		if t, ok := strings.CutPrefix(strings.TrimSpace(line), "# "); ok {
			return strings.TrimSpace(t)
		}
	}
	return path.Base(name)
}

// HTMLText returns a page's title and its readable text, without
// scripts, styles and navigation.
func HTMLText(page string) (title, text string) {
	z := html.NewTokenizer(strings.NewReader(page))
	var b strings.Builder
	skip := 0
	inTitle := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.TrimSpace(title), strings.Join(strings.Fields(b.String()), " ")
		case html.StartTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "script", "style", "nav", "header", "footer", "noscript", "svg":
				skip++
			case "title":
				inTitle = true
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "script", "style", "nav", "header", "footer", "noscript", "svg":
				if skip > 0 {
					skip--
				}
			case "title":
				inTitle = false
			case "p", "div", "li", "h1", "h2", "h3", "h4", "tr", "pre":
				b.WriteString("\n")
			}
		case html.TextToken:
			t := string(z.Text())
			if inTitle {
				title += t
			} else if skip == 0 {
				b.WriteString(t)
				b.WriteString(" ")
			}
		}
	}
}

func clip(s string) string {
	if len(s) <= maxDocChars {
		return s
	}
	s = s[:maxDocChars]
	return strings.ToValidUTF8(s, "")
}
