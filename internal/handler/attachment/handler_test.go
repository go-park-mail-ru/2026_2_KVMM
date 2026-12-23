package attachment

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeFilePreviewAndDownload(t *testing.T) {
	cases := []struct {
		name                      string
		body                      []byte
		preview                   bool
		wantType, wantDisposition string
	}{
		{"image preview", []byte("\x89PNG\r\n\x1a\ncontent"), true, "image/png", "inline"},
		{"video preview", []byte("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00"), true, "video/mp4", "inline"},
		{"download image", []byte("\x89PNG\r\n\x1a\ncontent"), false, "application/octet-stream", "attachment"},
		{"active content cannot be previewed", []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"><script>alert(1)</script></svg>"), true, "application/octet-stream", "attachment"},
		{"html disguised as image", []byte("<html><script>alert(1)</script></html>"), true, "application/octet-stream", "attachment"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "file")
			if err := os.WriteFile(path, tc.body, 0600); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			target := "/api/attachments/file"
			if tc.preview {
				target += "?preview=1"
			}
			request := httptest.NewRequest(http.MethodGet, target, nil)
			response := httptest.NewRecorder()
			serveFile(response, request, f, "file.png", int64(len(tc.body)))
			if response.Code != http.StatusOK || response.Header().Get("Content-Type") != tc.wantType || !strings.HasPrefix(response.Header().Get("Content-Disposition"), tc.wantDisposition) {
				t.Fatalf("status=%d, headers=%v", response.Code, response.Header())
			}
			if response.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(response.Header().Get("Content-Security-Policy"), "sandbox") {
				t.Fatalf("security headers: %v", response.Header())
			}
		})
	}
}

func TestServeFilePreviewSupportsRanges(t *testing.T) {
	data := []byte("\x00\x00\x00\x18ftypisom0123456789")
	path := filepath.Join(t.TempDir(), "video")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	request := httptest.NewRequest(http.MethodGet, "/api/attachments/file?preview=1", nil)
	request.Header.Set("Range", "bytes=0-7")
	response := httptest.NewRecorder()
	serveFile(response, request, f, "video.mp4", int64(len(data)))
	if response.Code != http.StatusPartialContent || response.Body.Len() != 8 || response.Header().Get("Content-Length") != "8" {
		t.Fatalf("range response: %d %d", response.Code, response.Body.Len())
	}
}
