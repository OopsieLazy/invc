package server

import (
	"encoding/json"
	"math"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

type metricsState struct {
	started      time.Time
	mu           sync.Mutex
	requests     uint64
	errors       uint64
	clientErrors uint64
	serverErrors uint64
	status       map[int]uint64
	latencySumMs float64
	latencyMaxMs float64
	inFlight     int64
}

func (s *Server) metricsState() *metricsState {
	s.metricsOnce.Do(func() {
		s.metrics = &metricsState{started: time.Now(), status: map[int]uint64{}}
	})
	return s.metrics
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// observe records real request/error/latency counters and optionally emits one
// structured JSON access-log line per request (never tokens, bodies or query
// strings). It wraps the whole handler chain so panics recovered inside still
// count as 500s.
func (s *Server) observe(next http.Handler) http.Handler {
	ms := s.metricsState()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ms.mu.Lock()
		ms.inFlight++
		ms.mu.Unlock()
		sw := &statusRecorder{ResponseWriter: w}
		start := time.Now()
		next.ServeHTTP(sw, r)
		if sw.status == 0 {
			sw.status = http.StatusOK
		}
		durMs := float64(time.Since(start).Microseconds()) / 1000.0
		ms.mu.Lock()
		ms.inFlight--
		ms.requests++
		ms.status[sw.status]++
		ms.latencySumMs += durMs
		if durMs > ms.latencyMaxMs {
			ms.latencyMaxMs = durMs
		}
		if sw.status >= 400 {
			ms.errors++
			if sw.status >= 500 {
				ms.serverErrors++
			} else {
				ms.clientErrors++
			}
		}
		ms.mu.Unlock()
		if s.AccessLog {
			s.writeAccessLog(r, sw.status, sw.bytes, durMs)
		}
	})
}

func (s *Server) writeAccessLog(r *http.Request, status int, bytes int64, durMs float64) {
	remote := ""
	if ip := clientIP(r); ip != nil {
		remote = ip.String()
	}
	rec := map[string]any{
		"ts":          time.Now().UTC().Format(time.RFC3339Nano),
		"method":      r.Method,
		"path":        r.URL.Path,
		"status":      status,
		"bytes":       bytes,
		"duration_ms": math.Round(durMs*1000) / 1000,
		"remote":      remote,
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return
	}
	w := s.AccessLogWriter
	if w == nil {
		w = os.Stderr
	}
	s.accessMu.Lock()
	_, _ = w.Write(append(line, '\n'))
	s.accessMu.Unlock()
}

func (s *Server) metricsHandler(w http.ResponseWriter, r *http.Request) {
	st, err := s.St.Stats(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	ms := s.metricsState()
	ms.mu.Lock()
	uptime := int64(time.Since(ms.started).Seconds())
	reqs, errs, ce, se, inflight := ms.requests, ms.errors, ms.clientErrors, ms.serverErrors, ms.inFlight
	sum, max := ms.latencySumMs, ms.latencyMaxMs
	status := make(map[string]uint64, len(ms.status))
	for code, n := range ms.status {
		status[strconv.Itoa(code)] = n
	}
	ms.mu.Unlock()
	avg := 0.0
	if reqs > 0 {
		avg = math.Round((sum/float64(reqs))*1000) / 1000
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":        s.Version,
		"uptime_seconds": uptime,
		"requests":       reqs,
		"errors":         errs,
		"client_errors":  ce,
		"server_errors":  se,
		"in_flight":      inflight,
		"latency_avg_ms": avg,
		"latency_max_ms": math.Round(max*1000) / 1000,
		"status_counts":  status,
		"items":          st.Items,
		"pieces":         st.Pieces,
		"bins":           st.Bins,
		"low":            st.Low,
		"projects":       st.Projects,
		"log_entries":    st.LogSize,
		"db_size_bytes":  st.DBBytes,
	})
}
