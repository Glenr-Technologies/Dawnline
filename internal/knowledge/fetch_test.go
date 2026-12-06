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

package knowledge

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTMLText(t *testing.T) {
	title, text := HTMLText(`<html><head><title>Reset a password</title><style>p{}</style></head>
		<body><nav>Home | Docs</nav><h1>Reset</h1><p>Open <b>Settings</b>.</p><script>alert(1)</script></body></html>`)
	if title != "Reset a password" {
		t.Errorf("title = %q", title)
	}
	if text != "Reset Open Settings ." {
		t.Errorf("text = %q", text)
	}
}

func TestFetchSitemapAndURLs(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<sitemapindex><sitemap><loc>` + srv.URL + `/docs.xml</loc></sitemap></sitemapindex>`))
	})
	mux.HandleFunc("/docs.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<urlset><url><loc>` + srv.URL + `/a</loc></url><url><loc>` + srv.URL + `/missing</loc></url></urlset>`))
	})
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<title>Page A</title><p>Rotate the key.</p>`))
	})
	f := &Fetcher{Client: srv.Client()}

	docs, err := f.Fetch(context.Background(), "sitemap", srv.URL+"/sitemap.xml")
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 || docs[0].Title != "Page A" || docs[0].Content != "Rotate the key." {
		t.Fatalf("docs = %+v", docs)
	}

	if _, err := f.Fetch(context.Background(), "urls", srv.URL+"/missing"); err == nil {
		t.Error("a source where every page fails should fail")
	}
}

func TestFetchArchive(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	add := func(name, body string) {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	add("docs-main/install.md", "# Install\n\nRun the binary.")
	add("docs-main/notes.md", "No heading here.")
	add("docs-main/logo.png", "png")
	tw.Close()
	gz.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(buf.Bytes())
	}))
	defer srv.Close()

	docs, err := (&Fetcher{Client: srv.Client()}).Fetch(context.Background(), "archive", srv.URL+"/docs.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 2 || docs[0].Title != "Install" || docs[1].Title != "notes.md" {
		t.Fatalf("docs = %+v", docs)
	}
	if !strings.HasSuffix(docs[0].URL, "#docs-main/install.md") {
		t.Errorf("url = %q", docs[0].URL)
	}
}

func TestFetchStaysOnTheSourceHost(t *testing.T) {
	// The internal server stands in for a cloud metadata or admin address.
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<title>Secret</title><p>internal credentials</p>`))
	}))
	defer internal.Close()

	mux := http.NewServeMux()
	docs := httptest.NewServer(mux)
	defer docs.Close()
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<urlset><url><loc>` + docs.URL + `/a</loc></url>` +
			`<url><loc>` + internal.URL + `/latest/meta-data</loc></url></urlset>`))
	})
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<title>Page A</title><p>Rotate the key.</p>`))
	})
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, internal.URL+"/latest/meta-data", http.StatusFound)
	})
	f := &Fetcher{Client: &http.Client{}}

	got, err := f.Fetch(context.Background(), "sitemap", docs.URL+"/sitemap.xml")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "Page A" {
		t.Errorf("sitemap docs = %+v, want only Page A", got)
	}

	if got, err := f.Fetch(context.Background(), "urls", docs.URL+"/moved"); err == nil {
		t.Errorf("a redirect to another host was followed: %+v", got)
	}
}
