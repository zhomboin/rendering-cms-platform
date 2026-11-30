package storage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"rendering-cms-platform/backend/internal/config"
)

func TestS3Endpoints(t *testing.T) {
	for _, separate := range []bool{false, true} {
		t.Run(map[bool]string{false: "shared", true: "container"}[separate], func(t *testing.T) {
			var mu sync.Mutex
			var methods []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/bucket-test/photo.png" {
					t.Errorf("unexpected storage path %s", r.URL.Path)
				}
				mu.Lock()
				methods = append(methods, r.Method)
				mu.Unlock()
			}))
			defer server.Close()

			cfg := config.S3Config{Endpoint: server.URL, Bucket: "bucket-test", AccessKeyID: "test", SecretAccessKey: "test", UsePathStyle: true}
			if separate {
				cfg.InternalEndpoint = server.URL
				cfg.Endpoint = "https://browser.example.invalid"
			}
			client, err := NewS3Client(cfg)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			putURL, err := client.PresignUploadURL(ctx, "photo.png", "image/png", 5, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			getURL, err := client.PresignDownloadURL(ctx, "photo.png", time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			for _, raw := range []string{putURL, getURL} {
				u, err := url.Parse(raw)
				if err != nil || u.Scheme+"://"+u.Host != cfg.Endpoint || u.Path != "/bucket-test/photo.png" {
					t.Fatal("browser URL did not use the configured signing endpoint")
				}
			}
			signed, _ := url.Parse(putURL)
			headers := strings.Split(signed.Query().Get("X-Amz-SignedHeaders"), ";")
			if !slices.Contains(headers, "content-length") || !slices.Contains(headers, "content-type") {
				t.Fatalf("signed PUT headers %v must bind size and media type", headers)
			}
			if err := client.PutObject(ctx, "photo.png", []byte("image"), "image/png", "public"); err != nil {
				t.Fatal(err)
			}
			if err := client.DeleteObject(ctx, "photo.png"); err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(methods, []string{"PUT", "DELETE"}) {
				t.Fatalf("server methods: %v", methods)
			}
		})
	}
}
