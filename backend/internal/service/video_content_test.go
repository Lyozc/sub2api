package service

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const testMP4 = "\x00\x00\x00\x14ftypisom\x00\x00\x02\x00isom\x00\x00\x00\x0cmdatdata"

func TestVideoDeliveryChecksHeaderTypeLengthAndRange(t *testing.T) {
	for _, tc := range []struct {
		name, mime, data, byteRange, contentRange string
		ok                                        bool
	}{
		{"mp4", "video/mp4", testMP4, "", "", true},
		{"octet stream", "application/octet-stream", testMP4, "", "", true},
		{"webm", "video/webm", "\x1a\x45\xdf\xa3\x9f\x42\x86\x81\x01\x42\x82\x84webm", "", "", true},
		{"wrong MIME", "text/html", testMP4, "", "", false},
		{"bad media", "video/mp4", "<!DOCTYPE html><html>error</html>", "", "", false},
		{"inline error", "application/octet-stream", "{\"error\":\"video not found\"}", "", "", false},
		{"empty", "video/mp4", "", "", "", false},
		{"truncated", "video/mp4", testMP4[:17], "", "", false},
		{"image file", "video/mp4", strings.Replace(testMP4, "isom", "avif", 1), "", "", false},
		{"small initial range", "video/mp4", testMP4[:4], "bytes=0-3", "bytes 0-3/32", true},
		{"range seek", "video/mp4", testMP4[16:20], "bytes=16-19", "bytes 16-19/32", true},
		{"unexpected partial", "video/mp4", testMP4[:4], "", "bytes 0-3/32", false},
		{"bad range", "video/mp4", "1234", "bytes=0-4", "bytes 0-4/32", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {tc.mime}}, ContentLength: int64(len(tc.data)), Body: io.NopCloser(strings.NewReader(tc.data))}
			if tc.contentRange != "" {
				resp.StatusCode = 206
				resp.Header.Set("Content-Range", tc.contentRange)
			} else {
				require.Equal(t, tc.ok, VideoContentType(tc.mime, []byte(tc.data)) != "")
			}
			err := prepareVideoContent(resp, tc.byteRange)
			if !tc.ok {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			b, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			require.Equal(t, tc.data, string(b))
		})
	}
}
