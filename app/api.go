package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
)

var validID = regexp.MustCompile("^[A-Za-z0-9_-]{1,48}$")

type Store interface {
	Ping(context.Context) error
	Put(context.Context, string, string) error
	Get(context.Context, string) (string, error)
}

type RedisStore struct{ Client *redis.Client }

func (s RedisStore) Ping(ctx context.Context) error { return s.Client.Ping(ctx).Err() }
func (s RedisStore) Put(ctx context.Context, id, note string) error {
	return s.Client.Set(ctx, "shift:"+id, note, 0).Err()
}
func (s RedisStore) Get(ctx context.Context, id string) (string, error) {
	return s.Client.Get(ctx, "shift:"+id).Result()
}

func Handler(db Store, host string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "alive") })
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		if db.Ping(r.Context()) != nil {
			unavailable(w, "ping")
			return
		}
		fmt.Fprintln(w, "ready")
	})
	entry := func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validID.MatchString(id) {
			http.Error(w, "invalid entry id", 400)
			return
		}
		if r.Method == "PUT" {
			data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(w, "maximum 1024 bytes", 413)
				return
			}
			note := strings.TrimSpace(string(data))
			if err != nil || note == "" || !utf8.Valid(data) {
				http.Error(w, "expected a nonempty UTF-8 note", 400)
				return
			}
			if db.Put(r.Context(), id, note) != nil {
				unavailable(w, "write")
				return
			}
			log.Printf("saved entry id=%s", id)
			fmt.Fprintf(w, "saved %s\n", id)
			return
		}
		note, err := db.Get(r.Context(), id)
		if errors.Is(err, redis.Nil) {
			http.Error(w, "entry not found", 404)
			return
		}
		if err != nil {
			unavailable(w, "read")
			return
		}
		log.Printf("read entry id=%s", id)
		fmt.Fprintln(w, note)
	}
	mux.HandleFunc("PUT /entries/{id}", entry)
	mux.HandleFunc("GET /entries/{id}", entry)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Replica", host)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		ctx, cancel := context.WithTimeout(r.Context(), 1200*time.Millisecond)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}

func unavailable(w http.ResponseWriter, op string) {
	log.Printf("redis %s failed: returning 503", op)
	http.Error(w, "datastore unavailable", http.StatusServiceUnavailable)
}
