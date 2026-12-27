package service

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

var errVideoContent = errors.New("invalid or incomplete video content")

// VideoContentType accepts the containers supported by Studio. A 200 response
// or a nominal video MIME type cannot turn an HTML/JSON error into a video.
func VideoContentType(contentType string, data []byte) string {
	if len(data) < 16 || len(data) > grokMediaPublicVideoMaxBytes {
		return ""
	}
	typ := videoHeaderType(contentType, data)
	if typ == "video/mp4" && int64(binary.BigEndian.Uint32(data)) > int64(len(data)) {
		return ""
	}
	return typ
}

func videoHeaderType(contentType string, header []byte) string {
	if len(header) < 12 {
		return ""
	}
	typ, _, err := mime.ParseMediaType(contentType)
	if err != nil && strings.TrimSpace(contentType) != "" {
		return ""
	}
	generic := typ == "" || typ == "application/octet-stream"
	if (generic || typ == "video/webm") && bytes.HasPrefix(header, []byte{0x1a, 0x45, 0xdf, 0xa3}) {
		return "video/webm"
	}
	if !generic && typ != "video/mp4" && typ != "video/quicktime" && typ != "video/x-m4v" {
		return ""
	}
	if string(header[4:8]) != "ftyp" {
		return ""
	}
	size := binary.BigEndian.Uint32(header)
	if size < 16 || size > 1<<20 || size%4 != 0 {
		return ""
	}
	switch string(header[8:12]) {
	case "heic", "heix", "hevc", "mif1", "msf1", "avif", "avis", "M4A ", "M4B ":
		return ""
	}
	return "video/mp4"
}

type videoBody struct {
	io.Reader
	io.Closer
}

// Inspect only the prefix and stream it back unchanged. Later byte ranges
// need not contain a container header and must only answer a range request.
func prepareVideoContent(resp *http.Response, byteRange string) error {
	if resp == nil || resp.Body == nil || resp.ContentLength > grokMediaPublicVideoMaxBytes {
		return errVideoContent
	}
	typ := resp.Header.Get("Content-Type")
	if typ != "" {
		m, _, err := mime.ParseMediaType(typ)
		if err != nil || (m != "video/mp4" && m != "video/quicktime" && m != "video/x-m4v" && m != "video/webm" && m != "application/octet-stream") {
			return errVideoContent
		}
	}
	length := resp.ContentLength
	if v := resp.Header.Get("Content-Length"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 || n > grokMediaPublicVideoMaxBytes || length > 0 && n != length {
			return errVideoContent
		}
		length = n
	}
	partial := resp.StatusCode == http.StatusPartialContent
	if !partial && resp.StatusCode != http.StatusOK || length == 0 {
		return errVideoContent
	}
	if partial {
		if !strings.HasPrefix(byteRange, "bytes=") {
			return errVideoContent
		}
		r := resp.Header.Get("Content-Range")
		if !strings.HasPrefix(r, "bytes ") {
			return errVideoContent
		}
		bounds, _, ok := strings.Cut(strings.TrimPrefix(r, "bytes "), "/")
		first, last, split := strings.Cut(bounds, "-")
		start, e1 := strconv.ParseInt(first, 10, 64)
		end, e2 := strconv.ParseInt(last, 10, 64)
		if !ok || !split || e1 != nil || e2 != nil || start < 0 || end < start || end-start >= grokMediaPublicVideoMaxBytes || (length > 0 && end-start+1 != length) {
			return errVideoContent
		}
		if start > 0 || end < 11 {
			return nil
		}
	}
	buf := bufio.NewReader(resp.Body)
	count := 16
	if partial {
		count = 12
	}
	head, err := buf.Peek(count)
	if err != nil {
		return errVideoContent
	}
	kind := videoHeaderType(typ, head)
	if kind == "" || !partial && length > 0 && (length < 16 || (kind == "video/mp4" && int64(binary.BigEndian.Uint32(head)) > length)) {
		return errVideoContent
	}
	resp.Body = &videoBody{Reader: buf, Closer: resp.Body}
	return nil
}
