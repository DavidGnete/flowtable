package media

import (
	"context"
	"errors"
	"image"
	"image/color"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Límites de carga (hallazgo M2 de docs/SEGURIDAD-HALLAZGOS.md).
const (
	// maxConcurrentDecodes: decodificaciones a la vez en toda la instancia.
	// Cada una puede ocupar hasta maxDecodeBytes de memoria.
	maxConcurrentDecodes = 2
	// defaultDecodeWait: cuánto espera una subida por un cupo antes de
	// responder 503 BUSY.
	defaultDecodeWait = 10 * time.Second
	// maxUploadsPerMinute: subidas por local y por minuto.
	maxUploadsPerMinute = 30
	// maxProofUploadsPerMinute: capturas de pago por local y por minuto. Es
	// un cupo aparte del de las fotos del panel: los clientes no pueden
	// dejar al dueño sin poder subir fotos (contracts.md §6.4).
	maxProofUploadsPerMinute = 30
)

// ErrRateLimited: el local superó su cupo de subidas por minuto (la API
// responde 429 RATE_LIMITED).
var ErrRateLimited = errors.New("media: too many uploads")

// ErrImageTooBig indica una imagen con demasiados píxeles (o que ocuparía
// demasiada memoria al decodificarla).
var ErrImageTooBig = errors.New("media: image too big")

// ErrBusy: no hubo cupo de decodificación a tiempo (la API responde 503 BUSY).
var ErrBusy = errors.New("media: busy")

// decodeSlots es el semáforo global de decodificaciones.
var decodeSlots = make(chan struct{}, maxConcurrentDecodes)

// acquireDecode espera un cupo hasta que ctx termine. Devuelve la función
// que lo libera.
func acquireDecode(ctx context.Context) (func(), error) {
	select {
	case decodeSlots <- struct{}{}:
		return func() { <-decodeSlots }, nil
	case <-ctx.Done():
		return nil, ErrBusy
	}
}

// bytesPerPixel estima la memoria por píxel de la imagen decodificada según
// su modelo de color. Lo desconocido se trata como el peor caso (8 bytes).
func bytesPerPixel(m color.Model) int {
	switch m {
	case color.GrayModel, color.AlphaModel:
		return 1
	case color.Gray16Model, color.Alpha16Model:
		return 2
	case color.YCbCrModel:
		return 3 // 4:4:4, el peor caso de image.YCbCr
	case color.RGBAModel, color.NRGBAModel, color.CMYKModel, color.NYCbCrAModel:
		return 4
	case color.RGBA64Model, color.NRGBA64Model:
		return 8
	}
	if _, ok := m.(color.Palette); ok {
		return 1
	}
	return 8
}

// fitsMemory dice si la imagen se puede decodificar sin pasar los topes de
// píxeles y de memoria. Una imagen de 16 bits por canal cuenta el doble.
func fitsMemory(cfg image.Config) bool {
	px := int64(cfg.Width) * int64(cfg.Height)
	return px <= maxPixels && px*int64(bytesPerPixel(cfg.ColorModel)) <= maxDecodeBytes
}

// uploadLimiter cuenta subidas por local en una ventana deslizante (en
// memoria, por instancia). Las llaves son IDs de locales ya resueltos.
type uploadLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	hits      map[uuid.UUID][]time.Time
	now       func() time.Time
	lastSweep time.Time
}

func newUploadLimiter(limit int, window time.Duration) *uploadLimiter {
	return &uploadLimiter{limit: limit, window: window, hits: map[uuid.UUID][]time.Time{}, now: time.Now}
}

// Allow registra una subida del local si no superó el límite.
func (l *uploadLimiter) Allow(storeID uuid.UUID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	cutoff := now.Add(-l.window)
	if now.Sub(l.lastSweep) > l.window {
		for k, ts := range l.hits {
			if len(ts) == 0 || !ts[len(ts)-1].After(cutoff) {
				delete(l.hits, k)
			}
		}
		l.lastSweep = now
	}
	ts := l.hits[storeID]
	i := 0
	for i < len(ts) && !ts[i].After(cutoff) {
		i++
	}
	ts = ts[i:]
	if len(ts) >= l.limit {
		l.hits[storeID] = ts
		return false
	}
	l.hits[storeID] = append(ts, now)
	return true
}
