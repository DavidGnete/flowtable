package media

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/image/draw"
)

// Comprobantes de pago (capturas de transferencias). Tienen datos personales
// (nombre, cuenta, a veces saldo): se guardan bajo private/, que el GET
// público nunca sirve (solo acepta llaves stores/… y demo/…), y se borran a
// los 30 días (lo hace order con DeleteProof).
//
// Firmas fijadas por el coordinador (contracts.md §6).

// ProofMaxSide es el lado mayor, en píxeles, del comprobante guardado: más
// que el de las fotos de productos para que se lean los números.
const ProofMaxSide = 1600

// proofKey: private/proofs/<storeID>/<uuid>.jpg.
var proofKey = regexp.MustCompile(`^private/proofs/(` + uuidRe + `)/` + uuidRe + `\.jpg$`)

// ProofImage es un comprobante ya validado, recodificado y guardado.
type ProofImage struct {
	Key    string   // private/proofs/<storeID>/<uuid>.jpg
	SHA256 [32]byte // de los bytes subidos: detecta la misma captura exacta
	DHash  uint64   // huella visual (difference hash 8×8): detecta capturas casi iguales
}

// ErrProofNotFound: la llave no existe o no es de ese local.
var ErrProofNotFound = errors.New("media: proof not found")

// ErrTooLarge: el archivo pesa más de MaxUploadBytes (la API responde 413
// IMAGE_TOO_LARGE).
var ErrTooLarge = errors.New("media: file too large")

// SaveProof valida (mismas reglas que Save: tipo real, 5 MB → ErrTooLarge,
// 24 MP → ErrImageTooBig, sin cupo de decodificación → ErrBusy, ilegible →
// ErrInvalidImage), recodifica a JPEG sin metadatos (lado máximo 1600 px) y
// guarda el comprobante. Cada local tiene un cupo de capturas por minuto:
// al superarlo → ErrRateLimited, antes de decodificar nada.
func (s *Store) SaveProof(storeID uuid.UUID, data []byte) (ProofImage, error) {
	if len(data) > MaxUploadBytes {
		return ProofImage{}, ErrTooLarge
	}
	if len(data) == 0 {
		return ProofImage{}, ErrInvalidImage
	}
	if s.proofUploads != nil && !s.proofUploads.Allow(storeID) {
		return ProofImage{}, ErrRateLimited
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.decodeWait)
	release, err := acquireDecode(ctx)
	cancel()
	if err != nil {
		return ProofImage{}, err
	}
	img, err := decodeScaled(data, ProofMaxSide)
	if err != nil {
		release()
		return ProofImage{}, err
	}
	hash := dHash(img)
	out, err := encodeJPEG(img)
	release()
	if err != nil {
		return ProofImage{}, err
	}
	p := ProofImage{
		Key:    "private/proofs/" + storeID.String() + "/" + uuid.NewString() + ".jpg",
		SHA256: sha256.Sum256(data),
		DHash:  hash,
	}
	if err := s.writeFile(p.Key, out); err != nil {
		return ProofImage{}, err
	}
	return p, nil
}

// proofPath valida la llave y devuelve su ruta dentro de s.dir y el local
// dueño. Cualquier llave fuera de la forma exacta es ErrProofNotFound.
func (s *Store) proofPath(key string) (string, string, error) {
	m := proofKey.FindStringSubmatch(key)
	if m == nil {
		return "", "", ErrProofNotFound
	}
	path := s.path(key)
	if rel, err := filepath.Rel(s.dir, path); err != nil || strings.HasPrefix(rel, "..") {
		return "", "", ErrProofNotFound
	}
	return path, m[1], nil
}

// OpenProof abre un comprobante del local. Llave inválida, de otro local o
// inexistente: ErrProofNotFound. Quien llama cierra el lector.
func (s *Store) OpenProof(storeID uuid.UUID, key string) (io.ReadCloser, error) {
	path, owner, err := s.proofPath(key)
	if err != nil || owner != storeID.String() {
		return nil, ErrProofNotFound
	}
	f, err := os.Open(path) // #nosec G304 -- llave validada con regex estricta y dentro de s.dir
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrProofNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("media open proof: %w", err)
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, ErrProofNotFound
	}
	return f, nil
}

// DeleteProof borra el archivo. Si ya no existe, no es error. Una llave que
// no es de comprobante devuelve ErrProofNotFound (nunca borra otra cosa).
func (s *Store) DeleteProof(key string) error {
	path, _, err := s.proofPath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("media delete proof: %w", err)
	}
	return nil
}

// storeDirRe es el nombre de la carpeta de un local en private/proofs/.
var storeDirRe = regexp.MustCompile(`^` + uuidRe + `$`)

// SweepOldProofs borra los archivos de private/proofs/<storeID>/ con fecha de
// modificación de hace más de olderThan, tengan o no fila en la base: cubre
// caídas a mitad de subida (temporales .upload-*) y filas borradas en
// cascada con su local o pedido (contracts.md §6.4). Solo entra en carpetas
// con nombre de UUID, solo borra archivos regulares (nunca sigue enlaces) y
// sigue con el resto si uno falla. Devuelve cuántos borró y el primer error.
func (s *Store) SweepOldProofs(olderThan time.Duration) (int, error) {
	root := filepath.Join(s.dir, "private", "proofs")
	stores, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("media sweep proofs: %w", err)
	}
	cutoff := time.Now().Add(-olderThan)
	n := 0
	var firstErr error
	keep := func(err error) {
		if firstErr == nil {
			firstErr = fmt.Errorf("media sweep proofs: %w", err)
		}
	}
	for _, sd := range stores {
		if !sd.IsDir() || !storeDirRe.MatchString(sd.Name()) {
			continue
		}
		dir := filepath.Join(root, sd.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			keep(err)
			continue
		}
		for _, f := range files {
			if !f.Type().IsRegular() {
				continue
			}
			info, err := f.Info()
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				keep(err)
				continue
			}
			if !info.ModTime().Before(cutoff) {
				continue
			}
			if err := os.Remove(filepath.Join(dir, f.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
				keep(err)
				continue
			}
			n++
		}
	}
	return n, firstErr
}

// HammingDistance cuenta los bits distintos entre dos huellas visuales.
// Dos capturas con distancia <= 6 se consideran la misma.
func HammingDistance(a, b uint64) int {
	return bits.OnesCount64(a ^ b)
}

// dHash es el difference hash 8×8: reduce a 9×8 en escala de grises y pone
// un bit por cada píxel más claro que su vecino de la derecha.
func dHash(img image.Image) uint64 {
	small := image.NewRGBA(image.Rect(0, 0, 9, 8))
	draw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
	var gray [8][9]uint32
	for y := range 8 {
		for x := range 9 {
			r, g, b, _ := small.At(x, y).RGBA()
			// Luma BT.601 en 16 bits.
			gray[y][x] = (299*r + 587*g + 114*b) / 1000
		}
	}
	var h uint64
	for y := range 8 {
		for x := range 8 {
			h <<= 1
			if gray[y][x] > gray[y][x+1] {
				h |= 1
			}
		}
	}
	return h
}
