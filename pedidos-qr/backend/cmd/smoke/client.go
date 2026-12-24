package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"
)

// client habla con la API como lo haría el navegador: solo HTTP.
type client struct {
	base   string
	http   *http.Client // peticiones normales, con tiempo límite
	stream *http.Client // SSE, sin tiempo límite (se cancela con el contexto)
}

func newClient(base string) *client {
	return &client{
		base:   strings.TrimRight(base, "/"),
		http:   &http.Client{Timeout: 15 * time.Second},
		stream: &http.Client{},
	}
}

// resp es una respuesta ya leída.
type resp struct {
	Status int
	Body   []byte
	Header http.Header
	Err    error // error de red (sin respuesta)
}

// errCode devuelve error.code del cuerpo, si viene en el formato de la API.
func (r resp) errCode() string {
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body, &e)
	return e.Error.Code
}

// errDetails devuelve error.details del cuerpo.
func (r resp) errDetails() map[string]any {
	var e struct {
		Error struct {
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body, &e)
	return e.Error.Details
}

// decode lee el cuerpo JSON en v.
func (r resp) decode(v any) error {
	if err := json.Unmarshal(r.Body, v); err != nil {
		return fmt.Errorf("JSON inválido: %w", err)
	}
	return nil
}

// summary resume la respuesta para el informe (sin volcar cuerpos enormes).
func (r resp) summary() string {
	if r.Err != nil {
		return "sin respuesta: " + r.Err.Error()
	}
	b := strings.Join(strings.Fields(string(r.Body)), " ")
	ct := r.Header.Get("Content-Type")
	if ct != "" && !strings.Contains(ct, "json") && !strings.HasPrefix(ct, "text/") {
		b = fmt.Sprintf("<%d bytes %s>", len(r.Body), ct)
	}
	if len(b) > 300 {
		b = b[:300] + "…"
	}
	return fmt.Sprintf("HTTP %d %s", r.Status, b)
}

type reqOpts struct {
	slug    string            // X-Store-Slug
	headers map[string]string // otros encabezados
}

func (c *client) do(ctx context.Context, method, path string, body any, o reqOpts) resp {
	var rd io.Reader
	ct := ""
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
		ct = "application/json"
	case *multipartBody:
		rd = bytes.NewReader(b.data)
		ct = b.contentType
	default:
		data, err := json.Marshal(b)
		if err != nil {
			return resp{Err: err}
		}
		rd = bytes.NewReader(data)
		ct = "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return resp{Err: err}
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if o.slug != "" {
		req.Header.Set("X-Store-Slug", o.slug)
	}
	for k, v := range o.headers {
		req.Header.Set(k, v)
	}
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

type multipartBody struct {
	data        []byte
	contentType string
}

func fileBody(field, filename string, content []byte) (*multipartBody, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile(field, filename)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(content); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return &multipartBody{data: buf.Bytes(), contentType: w.FormDataContentType()}, nil
}

// sseEvent es un evento recibido por un stream SSE.
type sseEvent struct {
	Name string
	Data string
	At   time.Time
}

// sseConn es un stream SSE abierto. Los eventos llegan por Events.
type sseConn struct {
	Status      int
	ContentType string
	Events      chan sseEvent
	cancel      context.CancelFunc
	mu          sync.Mutex
	closedErr   error
}

func (s *sseConn) Close() { s.cancel() }

// state describe la conexión para el informe: abierta o por qué se cerró.
func (s *sseConn) state() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closedErr == nil {
		return "conexión abierta"
	}
	return "conexión cerrada: " + s.closedErr.Error()
}

// openSSE abre un stream. Si la respuesta no es 200, devuelve el cuerpo en resp.
func (c *client) openSSE(ctx context.Context, path, slug string) (*sseConn, resp) {
	ctx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		cancel()
		return nil, resp{Err: err}
	}
	req.Header.Set("Accept", "text/event-stream")
	if slug != "" {
		req.Header.Set("X-Store-Slug", slug)
	}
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
	s := &sseConn{
		Status:      res.StatusCode,
		ContentType: res.Header.Get("Content-Type"),
		Events:      make(chan sseEvent, 64),
		cancel:      cancel,
	}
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
					case s.Events <- sseEvent{Name: name, Data: strings.Join(data, "\n"), At: time.Now()}:
					default: // nadie lee: se descarta
					}
				}
				name, data = "", nil
			case strings.HasPrefix(line, ":"):
				// comentario (ping)
			case strings.HasPrefix(line, "event:"):
				name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			case strings.HasPrefix(line, "data:"):
				data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			}
		}
		s.mu.Lock()
		s.closedErr = sc.Err()
		if s.closedErr == nil {
			s.closedErr = io.EOF
		}
		s.mu.Unlock()
	}()
	return s, resp{Status: res.StatusCode, Header: res.Header}
}

// drain descarta los eventos que ya llegaron.
func (s *sseConn) drain() {
	for {
		select {
		case _, ok := <-s.Events:
			if !ok {
				return
			}
		default:
			return
		}
	}
}

// waitFor espera un evento con ese nombre (o cualquiera de names) hasta timeout.
func (s *sseConn) waitFor(timeout time.Duration, names ...string) (sseEvent, bool) {
	t := time.NewTimer(timeout)
	defer t.Stop()
	for {
		select {
		case ev, ok := <-s.Events:
			if !ok {
				return sseEvent{}, false
			}
			for _, n := range names {
				if ev.Name == n {
					return ev, true
				}
			}
		case <-t.C:
			return sseEvent{}, false
		}
	}
}
