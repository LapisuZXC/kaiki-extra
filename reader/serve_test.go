package main

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestTheServerLeavesWhenNobodyReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var left atomic.Int64 // after the beginning
		begin := time.Now()
		h := whileUsed(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			time.Sleep(time.Hour) // a page that is open
		}), time.Minute, func() { left.Store(int64(time.Since(begin))) })
		time.Sleep(30 * time.Second)
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		synctest.Wait()
		if left.Load() != 0 {
			t.Fatal("left while a page was open")
		}
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if got := time.Duration(left.Load()); got != 30*time.Second+time.Hour+time.Minute {
			t.Errorf("left after %v", got)
		}
	})
}

func TestBooksDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/.config")
	if got, err := booksDir(); err != nil || got != home+"/Books" {
		t.Errorf("%q %v", got, err)
	}
}
