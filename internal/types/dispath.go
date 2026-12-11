package types

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type route struct {
	prefix  string
	mapping string
	handle  http.Handler
}

const maxLogBody = 64 << 10 // 日志最多保留 64KB，避免大响应拖死 UI

type statusWriter struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
	full   bool // 是否已截断
}

func (sw *statusWriter) WriteHeader(status int) {
	sw.status = status
	sw.ResponseWriter.WriteHeader(status)
}

func (sw *statusWriter) Write(b []byte) (int, error) {
	if sw.status == 0 {
		sw.status = http.StatusOK
	}
	// 只缓存前 maxLogBody，真实响应仍完整写出
	if !sw.full {
		remain := maxLogBody - sw.body.Len()
		if remain > 0 {
			if len(b) <= remain {
				sw.body.Write(b)
			} else {
				sw.body.Write(b[:remain])
				sw.full = true
			}
		} else {
			sw.full = true
		}
	}
	return sw.ResponseWriter.Write(b)
}

func truncateLogText(s string) string {
	if len(s) <= maxLogBody {
		return s
	}
	return s[:maxLogBody] + "\n...[truncated]"
}

func decodeResponseBody(sw *statusWriter) string {
	raw := sw.body.Bytes()
	if len(raw) == 0 {
		return ""
	}
	// 二进制资源不进日志正文
	ct := strings.ToLower(sw.Header().Get("Content-Type"))
	if strings.HasPrefix(ct, "image/") ||
		strings.HasPrefix(ct, "audio/") ||
		strings.HasPrefix(ct, "video/") ||
		strings.HasPrefix(ct, "font/") ||
		strings.Contains(ct, "octet-stream") {
		return "[binary " + ct + "]"
	}

	enc := strings.ToLower(sw.Header().Get("Content-Encoding"))
	isGzip := strings.Contains(enc, "gzip") ||
		(len(raw) > 2 && raw[0] == 0x1f && raw[1] == 0x8b)
	if isGzip {
		gr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return truncateLogText(string(raw))
		}
		defer gr.Close()
		plain, err := io.ReadAll(io.LimitReader(gr, maxLogBody+1))
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			return truncateLogText(string(raw))
		}
		return truncateLogText(string(plain))
	}
	return truncateLogText(string(raw))
}

func readRequestBody(r *http.Request) string {
	var parts []string
	if q := r.URL.Query(); len(q) > 0 {
		parts = append(parts, strings.Split(q.Encode(), "&")...)
	}

	if r.Body != nil {
		defer r.Body.Close()
		plain, err := io.ReadAll(io.LimitReader(r.Body, maxLogBody))
		// 读完限长后把原 body 补回（截断场景下后续 handler 也只拿到限长内容；大上传本就不该全进日志）
		r.Body = io.NopCloser(bytes.NewReader(plain))
		if err == nil && len(plain) > 0 {
			parts = append(parts,truncateLogText(string(plain)))
		}
	}
	return strings.Join(parts, "\n")
}

type routes []route

func buildRouters(items []route) routes {
	rs := make(routes, len(items))
	copy(rs, items)
	for i := range items {
		rs[i].prefix = normalizePrefix(items[i].prefix)
	}
	sort.SliceStable(rs, func(i, j int) bool {
		return len(rs[i].prefix) > len(rs[j].prefix)
	})
	return rs
}

func normalizePrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return "/"
	}
	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}
	if prefix != "/" {
		prefix = strings.TrimRight(prefix, "/")
	}
	return prefix
}

func (rs routes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	for _, rt := range rs {
		if rt.prefix == "/" || path == rt.prefix || strings.HasPrefix(path, rt.prefix+"/") {
			requestBody := readRequestBody(r)
			req := requestBody
			trim := strings.TrimSpace(req)
			raw := []byte(trim)
			var buf bytes.Buffer
			if err :=json.Indent(&buf,raw,""," ");err == nil{
				req =buf.String()
			}else{
				log.Printf("failed:%v , raw:%q",err,trim)
			}
				
			rt.handle.ServeHTTP(sw, r)
			Info(Log{
				Level:          LevelDispatch(sw.status),
				Mapping:        rt.mapping,
				Prefix:         rt.prefix,
				RequestMethod:  r.Method,
				ResponseStatus: strconv.Itoa(sw.status),
				Time:           time.Now().Format("2006-01-02 15:04:05"),
				URL:            FullRequestURL(r),
				RequestBody:    req,
				ResponseBody:   decodeResponseBody(sw),
			})
			return
		}
	}
	http.NotFound(w, r)
}

func newPortPrefix(port int, prefix string, strip bool) http.Handler {
	target, _ := url.Parse(LOCAL_HOST + ":" + strconv.Itoa(port))
	proxy := httputil.NewSingleHostReverseProxy(target)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strip {
			path := strings.TrimPrefix(r.URL.Path, prefix)
			if path == "" {
				path = "/"
			}
			if !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
			r.URL.Path = path
		}
		r.Host = net.JoinHostPort(LOCAL_HOST_NOT_PREFIX, strconv.Itoa(port))
		proxy.ServeHTTP(w, r)
	})
}

func newLocalStatic(prefix, absDir string, strip bool) (http.Handler, error) {
	if !filepath.IsAbs(absDir) && !(len(absDir) > 1 && absDir[0] == '\\' && absDir[1] == '\\') {
		return nil, fmt.Errorf("静态目录必须是绝对路径: %s", absDir)

	}
	info, err := os.Stat(absDir)
	if err != nil {
		return nil, fmt.Errorf("无法访问静态目录: %s", absDir)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("静态目录不存在: %s", absDir)
	}
	fs := http.FileServer(http.Dir(absDir))
	if prefix == "/" || !strip {
		return fs, nil
	}
	return http.StripPrefix(prefix, fs), nil

}

func buildFromConfig(data ConfigData) (routes, error) {
	items := make([]route, 0, len(data.Configs))
	for _, c := range data.Configs {
		prefix := normalizePrefix(c.Prefix)
		hasPort := c.Port > 0
		hasTarget := strings.TrimSpace(c.Target) != ""
		switch {
		case hasPort && hasTarget:
			return nil, fmt.Errorf("前缀 %s: port 与 target 不能同时填", prefix)
		case hasPort:
			items = append(items, route{prefix: prefix, mapping: strconv.Itoa(c.Port), handle: newPortPrefix(c.Port, prefix, *c.Strip)})
		case hasTarget:
			h, err := newLocalStatic(prefix, c.Target, *c.Strip)
			if err != nil {
				return nil, err
			}
			items = append(items, route{prefix: prefix, mapping: c.Target, handle: h})
		default:
			return nil, fmt.Errorf("前缀 %s: port 与 target 至少填一个", prefix)
		}
	}
	return buildRouters(items), nil
}
