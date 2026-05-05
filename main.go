package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type User struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Age  int    `json:"age"`
}

type Store struct {
	mp     map[int]User
	mx     sync.Mutex
	nextID int
}

var start *Store

func NewStore() *Store {
	return &Store{mp: make(map[int]User)}
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func (s *Store) CreateUser(name string, age int) User {
	s.mx.Lock()
	defer s.mx.Unlock()
	res := User{}
	s.nextID++
	res.ID = s.nextID
	res.Age = age
	res.Name = name
	s.mp[s.nextID] = res
	return res
}

func (s *Store) GetUser(id int) (User, bool) {
	s.mx.Lock()
	defer s.mx.Unlock()
	if f, ok := s.mp[id]; ok {
		return f, true
	}
	return User{}, false
}

func CreateUserHandler(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Error Body", 400)
		return
	}
	reader := strings.NewReader(string(data))

	decoder := json.NewDecoder(reader)

	var u User

	err = decoder.Decode(&u)
	if err != nil {
		http.Error(w, "Error Decode Json", 400)
		return
	}
	users := start.CreateUser(u.Name, u.Age)
	w.Header().Set("Content-Type", "application/json")
	encoder := json.NewEncoder(w)

	err = encoder.Encode(users)
	if err != nil {
		http.Error(w, "Error Json Encode", 400)
		return
	}
}

func GetUserHandler(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimPrefix(r.URL.Path, "/users/")

	n, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Error ID", 400)
		return
	}

	us, f := start.GetUser(n)
	if f == false {
		http.Error(w, "Not Found ID", 404)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	encode := json.NewEncoder(w)

	err = encode.Encode(us)
	if err != nil {
		http.Error(w, "Error Json Encode", 400)
		return
	}
}

func loggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &responseWriter{ResponseWriter: w, statusCode: 200}
		next.ServeHTTP(rw, r)
		logger.Info("http request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", rw.statusCode),
			slog.Duration("duration", time.Since(start)))
	})
}
func main() {
	mux := http.NewServeMux()
	start = NewStore()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	mux.Handle("/users", loggingMiddleware(logger, http.HandlerFunc(CreateUserHandler)))
	mux.Handle("/users/{id}", loggingMiddleware(logger, http.HandlerFunc(GetUserHandler)))
	http.ListenAndServe(":8080", mux)
}
