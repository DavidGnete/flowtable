package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// client habla con la app solo por HTTP, como el navegador. Un único
// transporte para todos los usuarios virtuales, sin tope de conexiones.
type client struct {
	base   string
	http   *http.Client // peticiones normales
	stream *http.Client // SSE (se cancelan con el contexto)
}

func newClient(base string, timeout time.Duration) *client {
	tr := &http.Transport{
		Proxy:               nil,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns:        0,
		MaxIdleConnsPerHost: 2000,
		IdleConnTimeout:     60 * time.Second,
	}
	return &client{
		base:   strings.TrimRight(base, "/"),
		http:   &http.Client{Transport: tr, Timeout: timeout},
		stream: &http.Client{Transport: tr},
	}
}

// limitConns pone un tope de conexiones abiertas a la vez contra la app (0:
// sin tope). Las peticiones que no alcanzan conexión esperan en el cliente, y
// esa espera cuenta en el tiempo medido.
func (c *client) limitConns(n int) {
	if tr, ok := c.http.Transport.(*http.Transport); ok {
		tr.MaxConnsPerHost = n
	}
}

// resp es una respuesta ya leída.
type resp struct {
	Status int
	Body   []byte
	Header http.Header
	Err    error // error de red o tiempo agotado (sin respuesta)
}

func (r resp) errCode() string {
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body, &e)
	return e.Error.Code
}

func (r resp) decode(v any) error {
	if err := json.Unmarshal(r.Body, v); err != nil {
		return fmt.Errorf("JSON inválido: %w", err)
	}
	return nil
}

func (r resp) summary() string {
	if r.Err != nil {
		return "sin respuesta: " + r.Err.Error()
	}
	b := strings.Join(strings.Fields(string(r.Body)), " ")
	if len(b) > 200 {
		b = b[:200] + "…"
	}
	return fmt.Sprintf("HTTP %d %s", r.Status, b)
}

// who es quién hace la petición: el local (panel) y la IP inventada.
type who struct {
	slug    string            // X-Store-Slug (panel)
	ip      string            // X-Load-Test-IP (vacío: la IP real)
	headers map[string]string // otros
}

func (c *client) do(ctx context.Context, method, path string, body any, w who) resp {
	var rd io.Reader
	ct := ""
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
		ct = "application/json"
	default:
		data, err := json.Marshal(b)
		if err != nil {
			return resp{Err: err}
		}
		rd = bytes.NewReader(data)
		ct = "application/json"
	}
	return c.doRaw(ctx, method, path, ct, rd, w)
}

// doRaw envía un cuerpo ya armado (p. ej. multipart) con su Content-Type.
func (c *client) doRaw(ctx context.Context, method, path, ct string, rd io.Reader, w who) resp {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return resp{Err: err}
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	w.apply(req)
	res, err := c.http.Do(req)
	if err != nil {
		return resp{Err: err}
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, 20<<20))
	if err != nil {
		return resp{Status: res.StatusCode, Header: res.Header, Err: err}
	}
	return resp{Status: res.StatusCode, Body: data, Header: res.Header}
}

func (w who) apply(req *http.Request) {
	if w.slug != "" {
		req.Header.Set("X-Store-Slug", w.slug)
	}
	if w.ip != "" {
		req.Header.Set("X-Load-Test-IP", w.ip)
	}
	for k, v := range w.headers {
		req.Header.Set(k, v)
	}
}

// sseEvent es un evento recibido por un stream SSE.
type sseEvent struct {
	Name string
	Data string
}

// sseConn es un stream abierto; Events se cierra cuando la conexión termina.
type sseConn struct {
	Events chan sseEvent
	cancel context.CancelFunc
}

func (s *sseConn) Close() { s.cancel() }

// openSSE abre un stream. Si no responde 200, devuelve la respuesta leída.
func (c *client) openSSE(ctx context.Context, path string, w who) (*sseConn, resp) {
	ctx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		cancel()
		return nil, resp{Err: err}
	}
	req.Header.Set("Accept", "text/event-stream")
	w.apply(req)
	res, err := c.stream.Do(req) //nolint:bodyclose // lo cierra la goroutine lectora
	if err != nil {
		cancel()
		return nil, resp{Err: err}
	}
	if res.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		_ = res.Body.Close()
		cancel()
		return nil, resp{Status: res.StatusCode, Body: data, Header: res.Header}
	}
	s := &sseConn{Events: make(chan sseEvent, 64), cancel: cancel}
	go func() {
		defer func() { _ = res.Body.Close() }()
		defer close(s.Events)
		sc := bufio.NewScanner(res.Body)
		name, data := "", []string{}
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if name != "" || len(data) > 0 {
					if name == "" {
						name = "message"
					}
					select {
					case s.Events <- sseEvent{Name: name, Data: strings.Join(data, "\n")}:
					default: // nadie lee: se descarta (basta con saber que algo cambió)
					}
				}
				name, data = "", nil
			case strings.HasPrefix(line, ":"):
			case strings.HasPrefix(line, "event:"):
				name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			case strings.HasPrefix(line, "data:"):
				data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			}
		}
	}()
	return s, resp{Status: res.StatusCode, Header: res.Header}
}
