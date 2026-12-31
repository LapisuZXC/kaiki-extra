package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/lines"
)

// LinesTitle is the title of the page with text from outside the books. It
// tells its window from the one with a book.
const LinesTitle = "Lines" + Mark

func (s *Server) linesPage(w http.ResponseWriter, _ *http.Request) {
	render(w, http.StatusOK, "lines.html", map[string]any{"Look": s.State.Look()})
}

func (s *Server) addLine(w http.ResponseWriter, r *http.Request) {
	var line struct {
		Text string `json:"text"`
	}
	// JSON may write one character as six.
	if !decode(w, r, &line, 6*lines.MaxBytes+1024) {
		return
	}
	saved(w, s.Lines.Add(line.Text))
}

func (s *Server) removeLine(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	saved(w, s.Lines.Remove(id))
}

func (s *Server) clearLines(w http.ResponseWriter, _ *http.Request) { saved(w, s.Lines.Clear()) }

func saved(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, lines.ErrText):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case err != nil:
		http.Error(w, "the line could not be saved", http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// lineEvents sends all lines, at once and after each change: a page that slept
// needs no history, and the lines are few.
func (s *Server) lineEvents(w http.ResponseWriter, r *http.Request) {
	out := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	for {
		all, changed := s.Lines.Now()
		if all == nil {
			all = []lines.Line{}
		}
		data, err := json.Marshal(all)
		if err != nil {
			return
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil || out.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-changed:
		}
	}
}
