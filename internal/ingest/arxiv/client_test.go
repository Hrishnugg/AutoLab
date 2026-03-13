package arxiv

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetchRecentParsesAtomFeed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write([]byte(`<?xml version='1.0' encoding='UTF-8'?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <id>http://arxiv.org/abs/2603.12345v1</id>
    <title>  Test Title  </title>
    <updated>2026-03-11T00:00:00Z</updated>
    <published>2026-03-10T00:00:00Z</published>
    <summary> A test abstract with   extra spacing. </summary>
    <author><name>Alice Example</name></author>
    <author><name>Bob Example</name></author>
    <link href="https://arxiv.org/abs/2603.12345v1" rel="alternate" type="text/html"/>
    <link href="https://arxiv.org/pdf/2603.12345v1" rel="related" type="application/pdf" title="pdf"/>
    <category term="cs.AI"/>
    <category term="cs.LG"/>
  </entry>
</feed>`))
	}))
	defer server.Close()

	client := NewClient(server.URL, 2*time.Second)

	entries, err := client.FetchRecent(context.Background(), []string{"cs.AI"}, 1)
	if err != nil {
		t.Fatalf("FetchRecent returned error: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}

	entry := entries[0]
	if entry.EntryID != "2603.12345v1" {
		t.Fatalf("unexpected entry id: %s", entry.EntryID)
	}
	if entry.Title != "Test Title" {
		t.Fatalf("unexpected title: %q", entry.Title)
	}
	if !strings.Contains(entry.PDFURL, "/pdf/2603.12345v1") {
		t.Fatalf("unexpected pdf url: %s", entry.PDFURL)
	}
	if len(entry.Authors) != 2 {
		t.Fatalf("expected 2 authors, got %d", len(entry.Authors))
	}
}
