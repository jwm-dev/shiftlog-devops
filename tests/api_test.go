package tests

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jwm-dev/shiftlog-devops/app"
	"github.com/redis/go-redis/v9"
)

type fake struct {
	note string
	err  error
}

func (s *fake) Ping(context.Context) error                  { return s.err }
func (s *fake) Put(_ context.Context, _, note string) error { s.note = note; return s.err }
func (s *fake) Get(context.Context, string) (string, error) { return s.note, s.err }

func check(t *testing.T, h http.Handler, method, path, body string, want int) string {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	if w.Code != want {
		t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, want)
	}
	if w.Header().Get("X-Replica") == "" {
		t.Fatal("missing replica")
	}
	return w.Body.String()
}
func TestHealthDuringOutage(t *testing.T) {
	h := app.Handler(&fake{err: errors.New("private detail")}, "one")
	check(t, h, "GET", "/healthz", "", 200)
	check(t, h, "GET", "/ready", "", 503)
	check(t, h, "PUT", "/entries/a", "note", 503)
	if strings.Contains(check(t, h, "GET", "/entries/a", "", 503), "private detail") {
		t.Fatal("error leaked")
	}
}
func TestSharedEntries(t *testing.T) {
	db := &fake{}
	a, b := app.Handler(db, "a"), app.Handler(db, "b")
	check(t, a, "GET", "/ready", "", 200)
	check(t, a, "PUT", "/entries/night-1", "  all clear ", 200)
	if check(t, b, "GET", "/entries/night-1", "", 200) != "all clear\n" {
		t.Fatal("wrong note")
	}
}
func TestValidation(t *testing.T) {
	h := app.Handler(&fake{err: redis.Nil}, "one")
	check(t, h, "GET", "/entries/missing", "", 404)
	check(t, h, "POST", "/entries/a", "note", 405)
	check(t, h, "PUT", "/entries/!", "note", 400)
	check(t, h, "PUT", "/entries/a", " ", 400)
	check(t, h, "PUT", "/entries/a", "\xff", 400)
	check(t, h, "PUT", "/entries/a", strings.Repeat("a", 1025), 413)
}
func TestRedisRoundTrip(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR for integration")
	}
	c := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("TEST_REDIS_PASSWORD")})
	defer c.Close()
	h := app.Handler(app.RedisStore{Client: c}, "integration")
	check(t, h, "GET", "/ready", "", 200)
	id := "test-" + rand.Text()
	defer c.Del(context.Background(), "shift:"+id)
	check(t, h, "PUT", "/entries/"+id, "resupply", 200)
	if check(t, h, "GET", "/entries/"+id, "", 200) != "resupply\n" {
		t.Fatal("wrong Redis value")
	}
}
