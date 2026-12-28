package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"mime/multipart"
	"net/textproto"
	"sync"
	"time"

	"github.com/google/uuid"
)

// persona es una persona de prueba (dueño o admin). Sus listas de lugares y
// eventos solo las toca su propia goroutine (una por etapa, una tras otra).
type persona struct {
	idx    int
	id     uuid.UUID
	name   string
	ip     string
	places []*item
	events []*item
	seq    int // para nombres únicos
}

func (p *persona) who() who {
	return who{ip: p.ip, headers: map[string]string{"X-Dev-Person": p.id.String()}}
}

// live cuenta lo que el servidor cuenta para el tope: lo no eliminado. Lo
// que un admin está eliminando no cuenta: así el tope nunca se marca mal.
func live(items []*item) int {
	n := 0
	for _, it := range items {
		it.mu.Lock()
		if !it.deleting && !it.deleted {
			n++
		}
		it.mu.Unlock()
	}
	return n
}

// item es un lugar o evento que creó la prueba, con lo que se sabe de él.
type item struct {
	mu     sync.Mutex
	kind   string // "place" | "event"
	id     string
	slug   string
	owner  int
	photos []string // ids de las fotos, en orden
	status string
	ready  bool // evento: ya tiene descripción y dirección para publicar

	hidden    bool      // oculto por el admin (o con un "ocultar" en curso)
	modAt     time.Time // inicio o fin de la última acción del admin
	deleting  bool      // el admin lo está eliminando o ya lo eliminó
	deleted   bool
	deletedAt time.Time

	// invisibleSince: desde cuándo seguro NO debe verse en público (borrador,
	// despublicado, oculto o eliminado). Cero: puede verse.
	invisibleSince time.Time
	why            string
}

// path es la ruta de /me del item.
func (it *item) path() string {
	if it.kind == "event" {
		return "/api/me/events/" + it.slug
	}
	return "/api/me/places/" + it.slug
}

// adminPath es la ruta de /admin del item.
func (it *item) adminPath(action string) string {
	if it.kind == "event" {
		return "/api/admin/events/" + it.id + "/" + action
	}
	return "/api/admin/places/" + it.id + "/" + action
}

// markInvisible anota que desde ya no debe verse en público. Con it.mu tomado.
func (it *item) markInvisible(why string) {
	if it.invisibleSince.IsZero() {
		it.invisibleSince = time.Now()
	}
	it.why = why
}

// invisibleBefore dice si ya era invisible antes de t (y por qué).
func (it *item) invisibleBefore(t time.Time) (bool, string) {
	it.mu.Lock()
	defer it.mu.Unlock()
	return !it.invisibleSince.IsZero() && it.invisibleSince.Before(t), it.why
}

// adminBusy: un 409 SUSPENDED o un 404 pueden venir del admin.
func (it *item) adminBusy() bool {
	return it.hidden || it.deleting || time.Since(it.modAt) < 5*time.Second
}

// ownerExpected son las respuestas esperadas de una acción del dueño sobre
// it, además de las propias de la acción, según lo que haga el admin.
func (it *item) ownerExpected(extra ...string) []string {
	it.mu.Lock()
	defer it.mu.Unlock()
	if it.deleting {
		extra = append(extra, "404")
	}
	if it.adminBusy() {
		extra = append(extra, "409 SUSPENDED")
	}
	return extra
}

// editable es lo que importa de PlaceEditable y EventEditable.
type editable struct {
	ID     string `json:"id"`
	Slug   string `json:"slug"`
	Status string `json:"status"`
	Photos []struct {
		ID string `json:"id"`
	} `json:"photos"`
	Missing []string `json:"missing"`
}

// registry son todos los lugares y eventos que creó la prueba.
type registry struct {
	mu     sync.Mutex
	bySlug map[string]*item
	all    []*item
}

func newRegistry() *registry { return &registry{bySlug: map[string]*item{}} }

// add guarda it; si su ruta ya era de otro item, devuelve ese otro.
func (r *registry) add(it *item) *item {
	r.mu.Lock()
	defer r.mu.Unlock()
	if old, ok := r.bySlug[it.slug]; ok && old.id != it.id {
		return old
	}
	r.bySlug[it.slug] = it
	r.all = append(r.all, it)
	return nil
}

func (r *registry) get(slug string) *item {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.bySlug[slug]
}

// random devuelve un item al azar (nil si no hay).
func (r *registry) random() *item {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.all) == 0 {
		return nil
	}
	return r.all[rand.IntN(len(r.all))] //nolint:gosec // simulación
}

// randomNotOf devuelve un item de otra persona (nil si no hay).
func (r *registry) randomNotOf(owner int) *item {
	for range 8 {
		it := r.random()
		if it != nil && it.owner != owner {
			return it
		}
	}
	return nil
}

func (r *registry) len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.all)
}

// testJPEGs genera fotos JPEG en memoria, distintas entre sí.
func testJPEGs(n int) ([][]byte, error) {
	out := make([][]byte, 0, n)
	for i := range n {
		const w, h = 800, 600
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		// Colores con & 0xff: siempre caben en un byte.
		c8 := func(v int) uint8 { return uint8(v & 0xff) } //nolint:gosec // acotado con & 0xff
		for y := range h {
			for x := range w {
				img.Set(x, y, color.RGBA{c8(40*i + 30 + x/8), c8(200 - 25*i + y/6), c8(90 + 20*i + (x+y)/16), 255})
			}
		}
		// Unas franjas para que no sea un degradado plano.
		for y := 100 + 30*i; y < 160+30*i; y++ {
			for x := range w {
				img.Set(x, y, color.RGBA{250, 250, 250, 255})
			}
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 82}); err != nil {
			return nil, err
		}
		out = append(out, buf.Bytes())
	}
	return out, nil
}

// photoBody arma el multipart de una foto (campos file y alt).
func photoBody(data []byte, alt string) ([]byte, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="foto.jpg"`)
	h.Set("Content-Type", "image/jpeg")
	fw, err := mw.CreatePart(h)
	if err != nil {
		return nil, "", err
	}
	if _, err := fw.Write(data); err != nil {
		return nil, "", err
	}
	if err := mw.WriteField("alt", alt); err != nil {
		return nil, "", err
	}
	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}

// platIP es la IP inventada de cada usuario virtual (X-Load-Test-IP): un
// rango aparte del de capacity.
func platIP(group, i int) string {
	return fmt.Sprintf("10.%d.%d.%d", 200+group, (i>>8)&0xff, i&0xff)
}
