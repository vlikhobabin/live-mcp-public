package aidata

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"live-mcp-for-1c/internal/config"
)

func testSettings(baseURL string, timeout time.Duration) config.Settings {
	return config.Settings{
		BaseURL:   baseURL,
		Username:  "read_user",
		Password:  "loopback-secret",
		VerifyTLS: false,
		Timeout:   timeout,
		CacheRoot: "/tmp/live-mcp-for-1c-tests",
	}
}

func TestPostQueryValidateStalledBodyIsUpstreamTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		// Headers are already delivered; the body stalls past the client
		// timeout, so io.ReadAll fails instead of httpClient.Do.
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte(`{"success":true,"service":"ai-data-read"}`))
	}))
	defer server.Close()

	client := New(testSettings(server.URL, 50*time.Millisecond))
	_, localError := client.PostQueryValidate(
		context.Background(),
		[]byte(`{"query":{"language":"1c","text":"ВЫБРАТЬ 1"}}`),
	)
	if localError == nil {
		t.Fatal("expected a local error for a stalled response body")
	}
	if localError.ErrorKind != "upstream_timeout" {
		t.Fatalf("error_kind = %q, want upstream_timeout", localError.ErrorKind)
	}
}

func TestPostQueryValidateInvalidUTF8IsInvalidResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"service":"ai-data-read","message":"`))
		_, _ = w.Write([]byte{0xff})
		_, _ = w.Write([]byte(`"}`))
	}))
	defer server.Close()

	client := New(testSettings(server.URL, time.Second))
	_, localError := client.PostQueryValidate(
		context.Background(),
		[]byte(`{"query":{"language":"1c","text":"ВЫБРАТЬ 1"}}`),
	)
	if localError == nil {
		t.Fatal("expected a local error for invalid UTF-8")
	}
	if localError.ErrorKind != "upstream_invalid_response" {
		t.Fatalf("error_kind = %q, want upstream_invalid_response", localError.ErrorKind)
	}
	if localError.HTTPStatus == nil || *localError.HTTPStatus != http.StatusOK {
		t.Fatalf("http_status = %v, want 200", localError.HTTPStatus)
	}
}

func TestGetIsOneBodylessRequestWithNoReplay(t *testing.T) {
	requests := 0
	var body []byte
	var contentType string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		body, _ = io.ReadAll(r.Body)
		contentType = r.Header.Get("Content-Type")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"service":"ai-data-read","status":"ok"}`))
	}))
	defer server.Close()

	client := New(testSettings(server.URL, time.Second))
	payload, localError := client.Get(context.Background(), PingPath)
	if localError != nil {
		t.Fatalf("Get: %v", localError)
	}
	if requests != 1 {
		t.Fatalf("request count = %d, want exactly 1", requests)
	}
	if len(body) != 0 {
		t.Fatalf("GET body = %q, want empty", body)
	}
	if contentType != "" {
		t.Fatalf("GET Content-Type = %q, want empty", contentType)
	}
	if payload.(map[string]any)["status"] != "ok" {
		t.Fatalf("payload = %v", payload)
	}
}

func TestGetRedirectIsSurfacedWithoutReplay(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		http.Redirect(w, r, "/ping/", http.StatusFound)
	}))
	defer server.Close()

	client := New(testSettings(server.URL, time.Second))
	_, localError := client.Get(context.Background(), PingPath)
	if localError == nil {
		t.Fatal("expected a local error for an unfollowed redirect")
	}
	if localError.ErrorKind != "upstream_invalid_response" {
		t.Fatalf("error_kind = %q", localError.ErrorKind)
	}
	if localError.HTTPStatus == nil || *localError.HTTPStatus != http.StatusFound {
		t.Fatalf("http_status = %v, want 302", localError.HTTPStatus)
	}
	if requests != 1 {
		t.Fatalf("redirect was replayed: request count = %d, want 1", requests)
	}
}

func TestGetIsNotReplayedWhenConnectionCloses(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The first call succeeds and would leave a reusable HTTP/1.1
		// connection. The second call is accepted and the socket is closed
		// before a response. A transport that silently replays an idempotent
		// GET would issue a third request; the contract requires one.
		if requests.Add(1) == 2 {
			hijacker, ok := w.(http.Hijacker)
			if !ok {
				t.Error("test server does not support hijacking")
				return
			}
			connection, _, err := hijacker.Hijack()
			if err == nil {
				_ = connection.Close()
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"service":"ai-data-read","status":"ok"}`))
	}))
	defer server.Close()

	client := New(testSettings(server.URL, time.Second))
	if _, localError := client.Get(context.Background(), PingPath); localError != nil {
		t.Fatalf("first GET: %v", localError)
	}
	_, localError := client.Get(context.Background(), PingPath)
	if localError == nil {
		t.Fatal("closed connection unexpectedly produced a service result")
	}
	if localError.ErrorKind != "upstream_connection_error" {
		t.Fatalf("error_kind = %q, want upstream_connection_error", localError.ErrorKind)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("request count = %d, want exactly 2 (no hidden replay)", got)
	}
}

func TestReadInactivityTimeoutResetsPerChunk(t *testing.T) {
	payload := []byte(
		`{"success":true,"service":"ai-data-read","status":"ok","padding":"abcdefghijklmnopqrstuvwxyz"}`,
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		w.WriteHeader(http.StatusOK)
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("test server cannot flush")
			return
		}
		// Total response time is well above the 500ms timeout, but every gap
		// between body chunks is below it. httpx read-timeout semantics make
		// this a success; a whole-response deadline would fail it.
		for offset := 0; offset < len(payload); offset += 10 {
			end := offset + 10
			if end > len(payload) {
				end = len(payload)
			}
			time.Sleep(180 * time.Millisecond)
			if _, err := w.Write(payload[offset:end]); err != nil {
				return
			}
			flusher.Flush()
		}
	}))
	defer server.Close()

	client := New(testSettings(server.URL, 500*time.Millisecond))
	result, localError := client.Get(context.Background(), PingPath)
	if localError != nil {
		t.Fatalf("dripped body should not time out: %v", localError)
	}
	if result.(map[string]any)["status"] != "ok" {
		t.Fatalf("payload = %v", result)
	}
}

func TestResponseHeaderIdleTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"service":"ai-data-read","status":"ok"}`))
	}))
	defer server.Close()

	client := New(testSettings(server.URL, 50*time.Millisecond))
	_, localError := client.Get(context.Background(), PingPath)
	if localError == nil {
		t.Fatal("expected a header idle timeout")
	}
	if localError.ErrorKind != "upstream_timeout" {
		t.Fatalf("error_kind = %q, want upstream_timeout", localError.ErrorKind)
	}
}

func rawLoopback(t *testing.T, handle func(net.Conn)) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		_ = connection.SetReadDeadline(time.Now().Add(time.Second))
		buffer := make([]byte, 4096)
		_, _ = connection.Read(buffer)
		handle(connection)
	}()
	return "http://" + listener.Addr().String()
}

func TestPartialHeaderContinuationIsReadTimeout(t *testing.T) {
	baseURL := rawLoopback(t, func(connection net.Conn) {
		_, _ = connection.Write([]byte(
			"HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nX-Partial: ",
		))
		time.Sleep(850 * time.Millisecond)
		_, _ = connection.Write([]byte("done\r\nContent-Length: 2\r\n\r\n{}"))
	})
	client := New(testSettings(baseURL, 100*time.Millisecond))
	started := time.Now()
	_, localError := client.Get(context.Background(), PingPath)
	elapsed := time.Since(started)
	if localError == nil || localError.ErrorKind != "upstream_timeout" {
		t.Fatalf("partial header: error = %v, want upstream_timeout", localError)
	}
	if elapsed >= 700*time.Millisecond {
		t.Fatalf("partial header timeout took %s, want below 700ms", elapsed)
	}
}

func TestGzipBodyContinuationIsReadTimeout(t *testing.T) {
	payload := []byte(`{"success":true,"service":"ai-data-read","status":"ok"}`)
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(payload); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	data := compressed.Bytes()
	split := len(data) / 2
	baseURL := rawLoopback(t, func(connection net.Conn) {
		_, _ = connection.Write([]byte(
			"HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n" +
				"Content-Encoding: gzip\r\nContent-Length: " +
				strconv.Itoa(len(data)) + "\r\n\r\n",
		))
		_, _ = connection.Write(data[:split])
		time.Sleep(850 * time.Millisecond)
		_, _ = connection.Write(data[split:])
	})
	client := New(testSettings(baseURL, 100*time.Millisecond))
	started := time.Now()
	_, localError := client.Get(context.Background(), PingPath)
	elapsed := time.Since(started)
	if localError == nil || localError.ErrorKind != "upstream_timeout" {
		t.Fatalf("gzip continuation: error = %v, want upstream_timeout", localError)
	}
	if elapsed >= 700*time.Millisecond {
		t.Fatalf("gzip continuation timeout took %s, want below 700ms", elapsed)
	}
}

func TestPostWriteTimeoutWithNonReadingPeer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		// Accept the connection but do not read for longer than the client
		// timeout. The 8 MiB request body exceeds the socket buffers, so the
		// write deadline must fire instead of waiting for the peer to close.
		time.Sleep(2 * time.Second)
		_ = connection.Close()
	}()

	baseURL := "http://" + listener.Addr().String()
	client := New(testSettings(baseURL, 100*time.Millisecond))
	body := []byte(
		`{"query":{"language":"1c","text":"` +
			strings.Repeat("x", 8<<20) +
			`"}}`,
	)
	started := time.Now()
	_, localError := client.Post(context.Background(), QueryValidatePath, body)
	elapsed := time.Since(started)
	if localError == nil || localError.ErrorKind != "upstream_timeout" {
		t.Fatalf("stalled write: error = %v, want upstream_timeout", localError)
	}
	if elapsed >= time.Second {
		t.Fatalf("stalled write timeout took %s, want below 1s", elapsed)
	}
}

func testTLSCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate test key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(
		rand.Reader,
		template,
		template,
		&privateKey.PublicKey,
		privateKey,
	)
	if err != nil {
		t.Fatalf("create test certificate: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: privateKey}
}

type slowWriteConn struct {
	net.Conn
	chunk int
	delay time.Duration
}

func (c *slowWriteConn) Write(buffer []byte) (int, error) {
	written := 0
	for written < len(buffer) {
		end := written + c.chunk
		if end > len(buffer) {
			end = len(buffer)
		}
		time.Sleep(c.delay)
		count, err := c.Conn.Write(buffer[written:end])
		written += count
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

func TestTLSHandshakeWholePhaseTimeout(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	certificate := testTLSCertificate(t)
	handshakeResult := make(chan error, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			handshakeResult <- err
			return
		}
		defer connection.Close()
		// ServerHello/certificate flight is split into 50-byte writes with
		// 65ms gaps. Every gap is below the 350ms read deadline, but the whole
		// handshake is longer; httpx treats the TLS handshake as one connect
		// phase, so the whole-handshake deadline must fire.
		slow := &slowWriteConn{
			Conn:  connection,
			chunk: 50,
			delay: 65 * time.Millisecond,
		}
		tlsServer := tls.Server(slow, &tls.Config{
			Certificates: []tls.Certificate{certificate},
		})
		handshakeResult <- tlsServer.Handshake()
	}()

	baseURL := "https://" + listener.Addr().String()
	client := New(testSettings(baseURL, 350*time.Millisecond))
	started := time.Now()
	_, localError := client.Get(context.Background(), PingPath)
	elapsed := time.Since(started)
	if localError == nil || localError.ErrorKind != "upstream_timeout" {
		t.Fatalf("chunked TLS handshake: error = %v, want upstream_timeout", localError)
	}
	if elapsed >= 2*time.Second {
		t.Fatalf("TLS handshake timeout took %s, want below 2s", elapsed)
	}
	// The timeout must win during the handshake, before any HTTP request.
	select {
	case err := <-handshakeResult:
		if err == nil {
			t.Fatal("TLS handshake completed; whole-phase timeout was not exercised")
		}
	default:
		// Still in the handshake when the client gave up: expected.
	}
}

func TestReportRoutesNotFoundAreExplicitWithoutFallback(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
	}))
	defer server.Close()

	client := New(testSettings(server.URL, time.Second))
	cases := []struct {
		method string
		path   string
		body   []byte
	}{
		{http.MethodGet, ReportListPath, nil},
		{http.MethodPost, ReportDescribePath, []byte(`{"schemaVersion":1,"report":"R"}`)},
		{http.MethodPost, ReportExecutePath, []byte(`{"schemaVersion":1,"report":"R","variant":"V"}`)},
	}
	for _, test := range cases {
		var localError *LocalError
		if test.method == http.MethodGet {
			_, localError = client.Get(context.Background(), test.path)
		} else {
			_, localError = client.Post(context.Background(), test.path, test.body)
		}
		if localError == nil {
			t.Fatalf("%s: expected an explicit local error", test.path)
		}
		if localError.ErrorKind != "upstream_invalid_response" {
			t.Fatalf("%s: error_kind = %q", test.path, localError.ErrorKind)
		}
		if localError.HTTPStatus == nil || *localError.HTTPStatus != http.StatusNotFound {
			t.Fatalf("%s: http_status = %v, want 404", test.path, localError.HTTPStatus)
		}
	}
	want := []string{
		"GET " + ReportListPath,
		"POST " + ReportDescribePath,
		"POST " + ReportExecutePath,
	}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Fatalf("requests = %v, want exactly %v (no fallback route)", paths, want)
	}
}
