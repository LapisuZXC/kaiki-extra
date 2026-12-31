package web_test

import (
	"bufio"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/lines"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/web"
)

func TestLinesReachAnOpenPage(t *testing.T) {
	s := start(t)
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.URL+"/lines/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Host = "localhost:4747"
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	stream := bufio.NewScanner(resp.Body)
	next := func() (all []lines.Line) {
		t.Helper()
		for stream.Scan() {
			if data, ok := strings.CutPrefix(stream.Text(), "data: "); ok {
				if err := json.Unmarshal([]byte(data), &all); err != nil {
					t.Fatal(err)
				}
				return all
			}
		}
		t.Fatal("the stream ended")
		return nil
	}
	if all := next(); all == nil || len(all) != 0 {
		t.Fatalf("a new page got %v", all)
	}
	const text = "<b>一</b>\n二"
	body, _ := json.Marshal(map[string]string{"text": text})
	if resp, why := s.ask(http.MethodPost, "/lines", string(body)); resp.StatusCode != http.StatusNoContent {
		t.Fatal(resp.Status, why)
	}
	all := next()
	if len(all) != 1 || all[0].Text != text {
		t.Fatalf("got %v", all)
	}
	s.ask(http.MethodPost, "/lines", `{"text":"三"}`)
	next()
	s.ask(http.MethodDelete, "/lines/"+strconv.FormatInt(all[0].ID, 10), "")
	if all := next(); len(all) != 1 || all[0].Text != "三" {
		t.Errorf("after a removal: %v", all)
	}
	s.ask(http.MethodDelete, "/lines", "")
	if all := next(); len(all) != 0 {
		t.Errorf("after clearing: %v", all)
	}
}

func TestLinesAreRefused(t *testing.T) {
	s := start(t)
	for name, c := range map[string]struct {
		body   string
		header []string
		want   int
	}{
		"empty":      {`{"text":" "}`, nil, http.StatusBadRequest},
		"too long":   {`{"text":"` + strings.Repeat("a", lines.MaxBytes+1) + `"}`, nil, http.StatusBadRequest},
		"other site": {`{"text":"一"}`, []string{"Origin", "https://example.org"}, http.StatusForbidden},
	} {
		if resp, _ := s.ask(http.MethodPost, "/lines", c.body, c.header...); resp.StatusCode != c.want {
			t.Errorf("%s: %s", name, resp.Status)
		}
	}
	if resp, page := s.ask(http.MethodGet, "/lines", ""); resp.StatusCode != http.StatusOK || !strings.Contains(page, "<title>"+web.LinesTitle+"</title>") {
		t.Errorf("the page: %s", resp.Status)
	}
}
