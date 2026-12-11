package app

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const mediaRetention = 10 * 24 * time.Hour

var cachedAttachmentPath = regexp.MustCompile(`^files/[a-zA-Z0-9]+(/info|/thumbnail|/preview)?$`)

type mediaDiskCache struct{ dir string }
type mediaHeaders struct {
	Type        string
	Disposition string
}

func (c *mediaDiskCache) key(base, user, path string) string {
	sum := sha256.Sum256([]byte(base + "\n" + user + "\n" + path))
	return filepath.Join(c.dir, hex.EncodeToString(sum[:])+".media")
}

func (c *mediaDiskCache) serve(w http.ResponseWriter, r *http.Request, key string) bool {
	f, err := os.Open(key)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || time.Since(info.ModTime()) >= mediaRetention {
		return false
	}
	reader := bufio.NewReader(f)
	line, err := reader.ReadString('\n')
	var headers mediaHeaders
	if err != nil || json.Unmarshal([]byte(line), &headers) != nil {
		return false
	}
	w.Header().Set("Content-Type", headers.Type)
	if headers.Disposition != "" {
		w.Header().Set("Content-Disposition", headers.Disposition)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", info.ModTime(), io.NewSectionReader(f, int64(len(line)), info.Size()-int64(len(line))))
	return true
}

// Disk errors must never interrupt a download. Only complete responses are committed.
type cacheWriter struct {
	file *os.File
	err  error
}

func (w *cacheWriter) Write(p []byte) (int, error) {
	if w.err == nil {
		_, w.err = w.file.Write(p)
	}
	return len(p), nil
}

func (c *mediaDiskCache) copy(w http.ResponseWriter, res *http.Response, key, path string) {
	ct := strings.ToLower(res.Header.Get("Content-Type"))
	if res.StatusCode != http.StatusOK || !(strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "video/") || (strings.HasSuffix(path, "/info") && strings.HasPrefix(ct, "application/json"))) {
		copyResponse(w, res)
		return
	}
	if os.MkdirAll(c.dir, 0700) != nil {
		copyResponse(w, res)
		return
	}
	f, err := os.CreateTemp(c.dir, "download-*.tmp")
	if err != nil {
		copyResponse(w, res)
		return
	}
	defer os.Remove(f.Name())
	cw := &cacheWriter{file: f}
	_ = json.NewEncoder(cw).Encode(mediaHeaders{res.Header.Get("Content-Type"), res.Header.Get("Content-Disposition")})
	body := res.Body
	res.Body = io.NopCloser(io.TeeReader(body, cw))
	for _, h := range []string{"Content-Type", "Content-Disposition"} {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(res.StatusCode)
	n, copyErr := io.Copy(w, res.Body)
	closeErr := f.Close()
	if copyErr == nil && cw.err == nil && closeErr == nil && (res.ContentLength < 0 || n == res.ContentLength) {
		_ = os.Rename(f.Name(), key)
	}
}

func (c *mediaDiskCache) prune(now time.Time) {
	entries, _ := os.ReadDir(c.dir)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		age := now.Sub(info.ModTime())
		if (strings.HasSuffix(entry.Name(), ".media") && age >= mediaRetention) || (strings.HasSuffix(entry.Name(), ".tmp") && age > 24*time.Hour) {
			_ = os.Remove(filepath.Join(c.dir, entry.Name()))
		}
	}
}

func (c *mediaDiskCache) run(ctx context.Context) {
	c.prune(time.Now())
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			c.prune(now)
		}
	}
}
