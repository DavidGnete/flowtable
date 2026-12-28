package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Plataforma N2 (contracts.md N2.1 a N2.7): crear, publicar, aislar y moderar
// lugares y eventos como personas de prueba (X-Dev-Person). Todo lo que crea
// lleva el prefijo "Smoke N2" y al final el Admin lo elimina con el motivo
// "smoke", así varias corridas no ensucian los listados públicos.

// Agentes responsables (.claude/skills/plataforma/agents.md).
const (
	ownerN2Places = "n2-me-places"
	ownerN2Events = "n2-me-events"
	ownerN2Admin  = "n2-admin-api"
	ownerN1Web    = "n1-web"
)

const (
	n2City      = "medellin"
	n2Prefix    = "Smoke N2 "
	n2JoinURL   = "https://meet.example.com/smoke-n2"
	n2Sofia     = "Sofía (prueba)"
	n2Andres    = "Andrés (prueba)"
	n2Admin     = "Admin (prueba)"
	n2HideNote  = "Prueba de moderación (smoke)"
	n2DelReason = "smoke"
)

// placeEd es lo que el smoke lee de PlaceEditable.
type placeEd struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	Type struct {
		Slug        string `json:"slug"`
		PathSegment string `json:"pathSegment"`
	} `json:"type"`
	Status         string   `json:"status"`
	ModerationNote string   `json:"moderationNote"`
	Description    string   `json:"description"`
	Address        string   `json:"address"`
	Photos         []any    `json:"photos"`
	PublicPath     string   `json:"publicPath"`
	Missing        []string `json:"missing"`
}

// eventEd es lo que el smoke lee de EventEditable.
type eventEd struct {
	ID           string   `json:"id"`
	Slug         string   `json:"slug"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	LocationKind string   `json:"locationKind"`
	JoinURL      *string  `json:"joinUrl"`
	Photos       []any    `json:"photos"`
	PublicPath   string   `json:"publicPath"`
	Missing      []string `json:"missing"`
}

// adminItem es un Item de /api/admin.
type adminItem struct {
	Kind           string `json:"kind"`
	ID             string `json:"id"`
	Name           string `json:"name"`
	Status         string `json:"status"`
	Deleted        bool   `json:"deleted"`
	OwnerName      string `json:"ownerName"`
	ModerationNote string `json:"moderationNote"`
}

// n2Target es algo creado por el smoke que el Admin elimina al final.
type n2Target struct {
	kind, id, name string
}

type n2State struct {
	sofia, andres, admin string // ids de las personas de prueba
	stamp                string
	hotel, site          placeEd
	virt, live           eventEd // evento virtual y presencial
	created              []n2Target
}

func (f *flow) plataformaSteps() {
	fmt.Println()
	fmt.Println("── Plataforma N2 ──")
	s := &n2State{stamp: time.Now().Format("150405.000")}
	f.n2Persons(s)
	if s.sofia == "" || s.andres == "" || s.admin == "" {
		return // sin personas no se puede crear nada
	}
	f.n2Guard(s)
	f.n2Place(s, "31", "hotel", "Hotel", &s.hotel)
	f.n2Place(s, "32", "tourist-site", "Sitio", &s.site)
	f.n2Virtual(s)
	f.n2InPerson(s)
	f.n2Isolation(s)
	f.n2Moderation(s)
	f.n2Cleanup(s)
}

// as hace una petición como una persona de prueba, desde el propio sitio
// (como el navegador en /publicar, /panel o /admin).
func (f *flow) as(person, method, path string, body any) resp {
	h := map[string]string{"Sec-Fetch-Site": "same-origin"}
	if person != "" {
		h["X-Dev-Person"] = person
	}
	return f.c.do(f.ctx, method, path, body, reqOpts{headers: h})
}

// page pide una página HTML de Next con más paciencia (en dev compila la
// primera vez).
func (f *flow) page(path string) resp {
	req, err := http.NewRequestWithContext(f.ctx, http.MethodGet, f.c.base+path, nil)
	if err != nil {
		return resp{Err: err}
	}
	res, err := (&http.Client{Timeout: 90 * time.Second}).Do(req)
	if err != nil {
		return resp{Err: err}
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, 20<<20))
	return resp{Status: res.StatusCode, Body: data, Header: res.Header, Err: err}
}

// 30. Personas de prueba.
func (f *flow) n2Persons(s *n2State) {
	f.r.step("30", "GET /dev/persons (Sofía, Andrés y Admin)", ownerCoord, func() (string, error) {
		r := f.get("/api/dev/persons", "")
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var out struct {
			Persons []struct {
				ID      string `json:"id"`
				Name    string `json:"name"`
				IsAdmin bool   `json:"isAdmin"`
			} `json:"persons"`
		}
		if err := r.decode(&out); err != nil {
			return r.summary(), err
		}
		for _, p := range out.Persons {
			switch {
			case p.Name == n2Sofia && !p.IsAdmin:
				s.sofia = p.ID
			case p.Name == n2Andres && !p.IsAdmin:
				s.andres = p.ID
			case p.Name == n2Admin && p.IsAdmin:
				s.admin = p.ID
			}
		}
		if s.sofia == "" || s.andres == "" || s.admin == "" {
			return r.summary(), fmt.Errorf("faltan personas de prueba (¿corriste make seed?)")
		}
		return fmt.Sprintf("%d personas", len(out.Persons)), nil
	})
}

// 30a-30b. Sin persona → 401; desde otro sitio → 403.
func (f *flow) n2Guard(s *n2State) {
	f.r.step("30a", "/me/places sin X-Dev-Person → 401", ownerCoord, func() (string, error) {
		r := f.as("", http.MethodGet, "/api/me/places", nil)
		if err := expect(r, http.StatusUnauthorized, ""); err != nil {
			return "", err
		}
		return r.errCode(), nil
	})
	f.r.step("30b", "POST /me/places desde otro sitio → 403 FORBIDDEN_ORIGIN", ownerCoord, func() (string, error) {
		r := f.c.do(f.ctx, http.MethodPost, "/api/me/places", map[string]any{
			"name": n2Prefix + "Origen " + s.stamp, "typeSlug": "hotel", "citySlug": n2City,
		}, reqOpts{headers: map[string]string{"X-Dev-Person": s.sofia, "Sec-Fetch-Site": "cross-site"}})
		return "", expect(r, http.StatusForbidden, "FORBIDDEN_ORIGIN")
	})
}

// 31 y 32. Un lugar (hotel o sitio turístico) de Sofía: crear, publicar sin
// foto (NOT_READY), subir foto, publicar sin descripción ni dirección y
// verlo en público.
func (f *flow) n2Place(s *n2State, id, typeSlug, label string, pl *placeEd) {
	name := n2Prefix + label + " " + s.stamp
	f.r.step(id, "POST /me/places ("+typeSlug+", borrador)", ownerN2Places, func() (string, error) {
		r := f.as(s.sofia, http.MethodPost, "/api/me/places", map[string]any{
			"name": name, "typeSlug": typeSlug, "citySlug": n2City,
		})
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		if err := r.decode(pl); err != nil || pl.ID == "" || pl.Slug == "" {
			return r.summary(), fmt.Errorf("respuesta sin id o slug")
		}
		s.created = append(s.created, n2Target{kind: "places", id: pl.ID, name: name})
		if pl.Status != "draft" || pl.Type.Slug != typeSlug {
			return r.summary(), fmt.Errorf("esperaba borrador de tipo %s, llegó %s/%s", typeSlug, pl.Status, pl.Type.Slug)
		}
		if !slices.Equal(pl.Missing, []string{"photos"}) {
			return r.summary(), fmt.Errorf("missing=%v, esperaba [photos]", pl.Missing)
		}
		return "slug " + pl.Slug, nil
	})
	f.r.step(id+"a", "publicar sin foto → 422 NOT_READY missing=[photos]", ownerN2Places, func() (string, error) {
		if pl.Slug == "" {
			return "", skip("no hay lugar")
		}
		r := f.as(s.sofia, http.MethodPost, "/api/me/places/"+pl.Slug+"/publish", nil)
		if err := expect(r, http.StatusUnprocessableEntity, "NOT_READY"); err != nil {
			return "", err
		}
		if m := fmt.Sprint(r.errDetails()["missing"]); m != "[photos]" {
			return r.summary(), fmt.Errorf("details.missing=%s, esperaba [photos]", m)
		}
		return "missing [photos]", nil
	})
	f.r.step(id+"b", "POST /me/places/{slug}/photos (JPEG generado)", ownerN2Places, func() (string, error) {
		if pl.Slug == "" {
			return "", skip("no hay lugar")
		}
		r, err := f.n2Upload(s.sofia, "/api/me/places/"+pl.Slug+"/photos", len(s.created))
		if err != nil {
			return "", err
		}
		if err := expectUpload(r); err != nil {
			return "", err
		}
		if err := r.decode(pl); err != nil {
			return r.summary(), err
		}
		if len(pl.Photos) != 1 || len(pl.Missing) != 0 {
			return r.summary(), fmt.Errorf("esperaba 1 foto y nada faltante, llegó %d fotos y missing=%v", len(pl.Photos), pl.Missing)
		}
		return "1 foto", nil
	})
	f.r.step(id+"c", "publicar sin descripción ni dirección → 200 published", ownerN2Places, func() (string, error) {
		if pl.Slug == "" {
			return "", skip("no hay lugar")
		}
		r := f.as(s.sofia, http.MethodPost, "/api/me/places/"+pl.Slug+"/publish", nil)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		if err := r.decode(pl); err != nil {
			return r.summary(), err
		}
		if pl.Status != "published" || pl.Description != "" || pl.Address != "" {
			return r.summary(), fmt.Errorf("esperaba published sin descripción ni dirección, llegó %s", pl.Status)
		}
		return pl.PublicPath, nil
	})
	f.r.step(id+"d", "aparece en /public/cities/medellin/places", ownerN2Places, func() (string, error) {
		if pl.Status != "published" {
			return "", skip("no se publicó")
		}
		found, r, err := f.n2Listed(pl.Slug, "")
		if err != nil {
			return r.summary(), err
		}
		if !found {
			return r.summary(), fmt.Errorf("no aparece %s en el listado de la ciudad", pl.Slug)
		}
		found, r, err = f.n2Listed(pl.Slug, pl.Type.PathSegment)
		if err != nil {
			return r.summary(), err
		}
		if !found {
			return r.summary(), fmt.Errorf("no aparece %s con type=%s", pl.Slug, pl.Type.PathSegment)
		}
		return "también en ?type=" + pl.Type.PathSegment, nil
	})
	f.r.step(id+"e", "GET /public/cities/medellin/pages/{slug} → kind place", ownerN2Places, func() (string, error) {
		if pl.Status != "published" {
			return "", skip("no se publicó")
		}
		r := f.get("/api/public/cities/"+n2City+"/pages/"+pl.Slug, "")
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var out struct {
			Kind  string `json:"kind"`
			Place struct {
				Slug   string `json:"slug"`
				Photos []any  `json:"photos"`
			} `json:"place"`
		}
		if err := r.decode(&out); err != nil {
			return r.summary(), err
		}
		if out.Kind != "place" || out.Place.Slug != pl.Slug || len(out.Place.Photos) != 1 {
			return r.summary(), fmt.Errorf("esperaba kind=place, slug %s y 1 foto", pl.Slug)
		}
		return "kind place, 1 foto", nil
	})
	f.r.step(id+"f", "página pública (Next) responde 200 con el nombre", ownerN1Web, func() (string, error) {
		if pl.Status != "published" || pl.PublicPath == "" {
			return "", skip("no se publicó")
		}
		r := f.page(pl.PublicPath)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		if !bytes.Contains(r.Body, []byte(name)) {
			return fmt.Sprintf("%d bytes", len(r.Body)), fmt.Errorf("el HTML no trae el nombre %q", name)
		}
		return pl.PublicPath, nil
	})
}

// 33. Evento virtual de Sofía.
func (f *flow) n2Virtual(s *n2State) {
	ev := &s.virt
	title := n2Prefix + "Virtual " + s.stamp
	f.r.step("33", "POST /me/events (presencial, borrador)", ownerN2Events, func() (string, error) {
		r := f.n2CreateEvent(s, title, ev)
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		if ev.Slug == "" || ev.ID == "" {
			return r.summary(), fmt.Errorf("respuesta sin id o slug")
		}
		if ev.Status != "draft" {
			return r.summary(), fmt.Errorf("esperaba borrador, llegó %s", ev.Status)
		}
		return "slug " + ev.Slug, nil
	})
	f.r.step("33a", "PATCH a virtual con joinUrl https y descripción", ownerN2Events, func() (string, error) {
		if ev.Slug == "" {
			return "", skip("no hay evento")
		}
		r := f.as(s.sofia, http.MethodPatch, "/api/me/events/"+ev.Slug, map[string]any{
			"locationKind": "virtual", "joinUrl": n2JoinURL,
			"description": "Charla en línea de prueba del smoke, con preguntas al final.",
		})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		if err := r.decode(ev); err != nil {
			return r.summary(), err
		}
		if ev.LocationKind != "virtual" || ev.JoinURL == nil || *ev.JoinURL != n2JoinURL {
			return r.summary(), fmt.Errorf("esperaba virtual con joinUrl %s", n2JoinURL)
		}
		if !slices.Equal(ev.Missing, []string{"photos"}) {
			return r.summary(), fmt.Errorf("missing=%v, esperaba [photos]", ev.Missing)
		}
		return "virtual, falta [photos]", nil
	})
	f.n2EventPhotoAndPublish(s, "33b", "33c", ev)
	f.r.step("33d", "página pública: locationKind=virtual con joinUrl", ownerN2Events, func() (string, error) {
		if ev.Status != "published" {
			return "", skip("no se publicó")
		}
		r := f.get("/api/public/cities/"+n2City+"/pages/"+ev.Slug, "")
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var out struct {
			Kind  string         `json:"kind"`
			Event map[string]any `json:"event"`
		}
		if err := r.decode(&out); err != nil {
			return r.summary(), err
		}
		if out.Kind != "event" || out.Event["locationKind"] != "virtual" || out.Event["joinUrl"] != n2JoinURL {
			return r.summary(), fmt.Errorf("esperaba kind=event, locationKind=virtual y joinUrl %s", n2JoinURL)
		}
		if a, _ := out.Event["address"].(string); a != "" || out.Event["lat"] != nil || out.Event["lng"] != nil {
			return r.summary(), fmt.Errorf("un evento virtual no lleva dirección ni coordenadas")
		}
		return "virtual, joinUrl " + n2JoinURL, nil
	})
	f.r.step("33e", "listado de eventos de Medellín: locationKind=virtual", ownerN2Events, func() (string, error) {
		if ev.Status != "published" {
			return "", skip("no se publicó")
		}
		r := f.get("/api/public/cities/"+n2City+"/events?limit=48", "")
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var out struct {
			Events []map[string]any `json:"events"`
		}
		if err := r.decode(&out); err != nil {
			return r.summary(), err
		}
		for _, e := range out.Events {
			if e["slug"] == ev.Slug {
				if e["locationKind"] != "virtual" {
					return r.summary(), fmt.Errorf("la tarjeta trae locationKind=%v", e["locationKind"])
				}
				return fmt.Sprintf("%d eventos", len(out.Events)), nil
			}
		}
		return fmt.Sprintf("%d eventos", len(out.Events)), fmt.Errorf("no aparece %s", ev.Slug)
	})
}

// 34. Evento presencial: el enlace no se acepta y no sale en público.
func (f *flow) n2InPerson(s *n2State) {
	ev := &s.live
	title := n2Prefix + "Presencial " + s.stamp
	f.r.step("34", "POST /me/events (presencial, borrador)", ownerN2Events, func() (string, error) {
		r := f.n2CreateEvent(s, title, ev)
		if err := expect(r, http.StatusCreated, ""); err != nil {
			return "", err
		}
		if ev.Slug == "" || ev.ID == "" {
			return r.summary(), fmt.Errorf("respuesta sin id o slug")
		}
		return "slug " + ev.Slug, nil
	})
	f.r.step("34a", "PATCH presencial con joinUrl → 422 VALIDATION_ERROR", ownerN2Events, func() (string, error) {
		if ev.Slug == "" {
			return "", skip("no hay evento")
		}
		r := f.as(s.sofia, http.MethodPatch, "/api/me/events/"+ev.Slug, map[string]any{"joinUrl": n2JoinURL})
		if err := expect(r, http.StatusUnprocessableEntity, "VALIDATION_ERROR"); err != nil {
			return "", err
		}
		if fld := r.errDetails()["field"]; fld != "joinUrl" {
			return r.summary(), fmt.Errorf("details.field=%v, esperaba joinUrl", fld)
		}
		return "field joinUrl", nil
	})
	f.r.step("34b", "PATCH descripción y dirección", ownerN2Events, func() (string, error) {
		if ev.Slug == "" {
			return "", skip("no hay evento")
		}
		r := f.as(s.sofia, http.MethodPatch, "/api/me/events/"+ev.Slug, map[string]any{
			"description": "Encuentro presencial de prueba del smoke, entrada libre.",
			"venueName":   "Salón de prueba", "address": "Calle 10 # 40-20, El Poblado",
		})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		if err := r.decode(ev); err != nil {
			return r.summary(), err
		}
		if ev.JoinURL != nil && *ev.JoinURL != "" {
			return r.summary(), fmt.Errorf("un evento presencial no debe tener joinUrl")
		}
		return "falta " + fmt.Sprint(ev.Missing), nil
	})
	f.n2EventPhotoAndPublish(s, "34c", "34d", ev)
	f.r.step("34e", "página pública: in_person y sin joinUrl", ownerN2Events, func() (string, error) {
		if ev.Status != "published" {
			return "", skip("no se publicó")
		}
		r := f.get("/api/public/cities/"+n2City+"/pages/"+ev.Slug, "")
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var out struct {
			Kind  string         `json:"kind"`
			Event map[string]any `json:"event"`
		}
		if err := r.decode(&out); err != nil {
			return r.summary(), err
		}
		if out.Kind != "event" || out.Event["locationKind"] != "in_person" {
			return r.summary(), fmt.Errorf("esperaba kind=event y locationKind=in_person")
		}
		if j, ok := out.Event["joinUrl"]; ok && j != nil && j != "" {
			return r.summary(), fmt.Errorf("la API pública trae joinUrl=%v en un evento presencial", j)
		}
		return "in_person, joinUrl null", nil
	})
}

// n2EventPhotoAndPublish: foto (paso idPhoto) y publicar (paso idPub).
func (f *flow) n2EventPhotoAndPublish(s *n2State, idPhoto, idPub string, ev *eventEd) {
	f.r.step(idPhoto, "POST /me/events/{slug}/photos (JPEG generado)", ownerN2Events, func() (string, error) {
		if ev.Slug == "" {
			return "", skip("no hay evento")
		}
		r, err := f.n2Upload(s.sofia, "/api/me/events/"+ev.Slug+"/photos", len(s.created))
		if err != nil {
			return "", err
		}
		if err := expectUpload(r); err != nil {
			return "", err
		}
		if err := r.decode(ev); err != nil {
			return r.summary(), err
		}
		if len(ev.Photos) != 1 || len(ev.Missing) != 0 {
			return r.summary(), fmt.Errorf("esperaba 1 foto y nada faltante, llegó %d fotos y missing=%v", len(ev.Photos), ev.Missing)
		}
		return "1 foto", nil
	})
	f.r.step(idPub, "POST /me/events/{slug}/publish → 200 published", ownerN2Events, func() (string, error) {
		if ev.Slug == "" {
			return "", skip("no hay evento")
		}
		r := f.as(s.sofia, http.MethodPost, "/api/me/events/"+ev.Slug+"/publish", nil)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		if err := r.decode(ev); err != nil {
			return r.summary(), err
		}
		if ev.Status != "published" {
			return r.summary(), fmt.Errorf("esperaba published, llegó %s", ev.Status)
		}
		return ev.PublicPath, nil
	})
}

// 35. Andrés no ve, no edita ni publica lo de Sofía.
func (f *flow) n2Isolation(s *n2State) {
	f.r.step("35", "aislamiento: Andrés no ve, edita ni publica el hotel de Sofía", ownerN2Places, func() (string, error) {
		if s.hotel.Slug == "" {
			return "", skip("no hay hotel")
		}
		base := "/api/me/places/" + s.hotel.Slug
		if err := f.n2All404(s.andres, base, "PLACE_NOT_FOUND"); err != nil {
			return "", err
		}
		r := f.as(s.sofia, http.MethodGet, base, nil)
		var pl placeEd
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", fmt.Errorf("la dueña ya no lo ve: %w", err)
		}
		if err := r.decode(&pl); err != nil || pl.Name != s.hotel.Name {
			return r.summary(), fmt.Errorf("el nombre cambió")
		}
		r = f.as(s.andres, http.MethodGet, "/api/me/places", nil)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		if bytes.Contains(r.Body, []byte(s.hotel.Slug)) {
			return r.summary(), fmt.Errorf("GET /me/places de Andrés lista el hotel de Sofía")
		}
		return "GET, PATCH y publish → 404", nil
	})
	f.r.step("35a", "aislamiento: Andrés no ve, edita ni publica el evento de Sofía", ownerN2Events, func() (string, error) {
		if s.virt.Slug == "" {
			return "", skip("no hay evento")
		}
		base := "/api/me/events/" + s.virt.Slug
		if err := f.n2All404(s.andres, base, ""); err != nil {
			return "", err
		}
		r := f.as(s.andres, http.MethodGet, "/api/me/events", nil)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		if bytes.Contains(r.Body, []byte(s.virt.Slug)) {
			return r.summary(), fmt.Errorf("GET /me/events de Andrés lista el evento de Sofía")
		}
		return "GET, PATCH y publish → 404", nil
	})
}

// n2All404 pide, edita y publica base como person y espera 404 en las tres.
func (f *flow) n2All404(person, base, code string) error {
	tries := []struct {
		what, method, path string
		body               any
	}{
		{"GET", http.MethodGet, base, nil},
		{"PATCH", http.MethodPatch, base, map[string]any{"description": "Cambio de Andrés: no debería quedar."}},
		{"publish", http.MethodPost, base + "/publish", nil},
		{"unpublish", http.MethodPost, base + "/unpublish", nil},
	}
	for _, t := range tries {
		if err := expect(f.as(person, t.method, t.path, t.body), http.StatusNotFound, code); err != nil {
			return fmt.Errorf("%s: %w", t.what, err)
		}
	}
	return nil
}

// 36. Moderación del hotel por el Admin.
func (f *flow) n2Moderation(s *n2State) {
	h := &s.hotel
	hidden := false
	f.r.step("36", "Admin oculta el hotel sin motivo → 422 REASON_REQUIRED", ownerN2Admin, func() (string, error) {
		if h.ID == "" {
			return "", skip("no hay hotel")
		}
		r := f.as(s.admin, http.MethodPost, "/api/admin/places/"+h.ID+"/hide", map[string]any{"reason": "  "})
		return "", expect(r, http.StatusUnprocessableEntity, "REASON_REQUIRED")
	})
	f.r.step("36a", "Admin oculta el hotel con motivo → suspended", ownerN2Admin, func() (string, error) {
		if h.ID == "" {
			return "", skip("no hay hotel")
		}
		r := f.as(s.admin, http.MethodPost, "/api/admin/places/"+h.ID+"/hide", map[string]any{"reason": n2HideNote})
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var it adminItem
		if err := r.decode(&it); err != nil {
			return r.summary(), err
		}
		if it.Status != "suspended" || it.ModerationNote != n2HideNote || it.OwnerName != n2Sofia {
			return r.summary(), fmt.Errorf("esperaba suspended, con el motivo y dueña %s", n2Sofia)
		}
		hidden = true
		return "suspended", nil
	})
	f.r.step("36b", "oculto: fuera del listado y su página da 404", ownerN2Places, func() (string, error) {
		if !hidden {
			return "", skip("no se ocultó")
		}
		found, r, err := f.n2Listed(h.Slug, "")
		if err != nil {
			return r.summary(), err
		}
		if found {
			return "", fmt.Errorf("el hotel oculto sigue en el listado público")
		}
		r = f.get("/api/public/cities/"+n2City+"/pages/"+h.Slug, "")
		if err := expect(r, http.StatusNotFound, "PAGE_NOT_FOUND"); err != nil {
			return "", fmt.Errorf("API: %w", err)
		}
		if p := f.page(h.PublicPath); p.Err != nil || p.Status != http.StatusNotFound {
			return p.summary(), fmt.Errorf("página de Next: esperaba HTTP 404")
		}
		return "API y Next → 404", nil
	})
	f.r.step("36c", "Sofía ve el motivo y no puede publicar → 409 SUSPENDED", ownerN2Places, func() (string, error) {
		if !hidden {
			return "", skip("no se ocultó")
		}
		r := f.as(s.sofia, http.MethodGet, "/api/me/places/"+h.Slug, nil)
		var pl placeEd
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		if err := r.decode(&pl); err != nil || pl.Status != "suspended" || pl.ModerationNote != n2HideNote {
			return r.summary(), fmt.Errorf("esperaba suspended con moderationNote")
		}
		return "", expect(f.as(s.sofia, http.MethodPost, "/api/me/places/"+h.Slug+"/publish", nil), http.StatusConflict, "SUSPENDED")
	})
	f.r.step("36d", "Admin reactiva el hotel → draft sin nota", ownerN2Admin, func() (string, error) {
		if !hidden {
			return "", skip("no se ocultó")
		}
		r := f.as(s.admin, http.MethodPost, "/api/admin/places/"+h.ID+"/unhide", nil)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var it adminItem
		if err := r.decode(&it); err != nil {
			return r.summary(), err
		}
		if it.Status != "draft" || it.ModerationNote != "" {
			return r.summary(), fmt.Errorf("esperaba draft sin nota, llegó %s %q", it.Status, it.ModerationNote)
		}
		r = f.as(s.sofia, http.MethodGet, "/api/me/places/"+h.Slug, nil)
		var pl placeEd
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		if err := r.decode(&pl); err != nil || pl.Status != "draft" {
			return r.summary(), fmt.Errorf("la dueña no lo ve como borrador")
		}
		return "draft", nil
	})
	f.r.step("36e", "Admin ve el registro de las acciones", ownerN2Admin, func() (string, error) {
		if !hidden {
			return "", skip("no se ocultó")
		}
		r := f.as(s.admin, http.MethodGet, "/api/admin/actions?limit=50", nil)
		if err := expect(r, http.StatusOK, ""); err != nil {
			return "", err
		}
		var out struct {
			Actions []struct {
				TargetID string `json:"targetId"`
				Action   string `json:"action"`
			} `json:"actions"`
		}
		if err := r.decode(&out); err != nil {
			return r.summary(), err
		}
		seen := map[string]bool{}
		for _, a := range out.Actions {
			if a.TargetID == h.ID {
				seen[a.Action] = true
			}
		}
		if !seen["hide"] || !seen["unhide"] {
			return r.summary(), fmt.Errorf("faltan hide y unhide del hotel en el registro: %v", seen)
		}
		return "hide y unhide registrados", nil
	})
	f.r.step("36f", "Andrés (no admin) en /admin/items → 403", ownerN2Admin, func() (string, error) {
		r := f.as(s.andres, http.MethodGet, "/api/admin/items", nil)
		if err := expect(r, http.StatusForbidden, "FORBIDDEN"); err != nil {
			return "", err
		}
		r = f.as(s.andres, http.MethodPost, "/api/admin/places/"+s.hotel.ID+"/hide", map[string]any{"reason": "no"})
		if s.hotel.ID != "" {
			if err := expect(r, http.StatusForbidden, "FORBIDDEN"); err != nil {
				return "", fmt.Errorf("hide: %w", err)
			}
		}
		return "items y hide → 403", nil
	})
}

// 37. Limpieza: el Admin elimina lo creado (y lo que hayan dejado corridas
// anteriores que fallaron a medias).
func (f *flow) n2Cleanup(s *n2State) {
	f.r.step("37", "Admin elimina lo creado (motivo \"smoke\")", ownerN2Admin, func() (string, error) {
		if len(s.created) == 0 {
			return "", skip("no se creó nada")
		}
		for _, t := range s.created {
			r := f.as(s.admin, http.MethodPost, "/api/admin/"+t.kind+"/"+t.id+"/delete", map[string]any{"reason": n2DelReason})
			if err := expect(r, http.StatusOK, ""); err != nil {
				return "", fmt.Errorf("%s: %w", t.name, err)
			}
			var it adminItem
			if err := r.decode(&it); err != nil || !it.Deleted {
				return r.summary(), fmt.Errorf("%s: esperaba deleted=true", t.name)
			}
		}
		return fmt.Sprintf("%d eliminados", len(s.created)), nil
	})
	f.r.step("37a", "eliminados: fuera de lo público y de /me", ownerN2Admin, func() (string, error) {
		if len(s.created) == 0 {
			return "", skip("no se creó nada")
		}
		for _, pl := range []placeEd{s.site} {
			if pl.Slug == "" {
				continue
			}
			found, r, err := f.n2Listed(pl.Slug, "")
			if err != nil {
				return r.summary(), err
			}
			if found {
				return "", fmt.Errorf("%s sigue en el listado público", pl.Slug)
			}
		}
		for _, p := range []string{s.site.Slug, s.virt.Slug, s.live.Slug} {
			if p == "" {
				continue
			}
			if err := expect(f.get("/api/public/cities/"+n2City+"/pages/"+p, ""), http.StatusNotFound, "PAGE_NOT_FOUND"); err != nil {
				return "", fmt.Errorf("%s: %w", p, err)
			}
		}
		for _, p := range []string{s.hotel.Slug, s.site.Slug} {
			if p == "" {
				continue
			}
			if err := expect(f.as(s.sofia, http.MethodGet, "/api/me/places/"+p, nil), http.StatusNotFound, ""); err != nil {
				return "", fmt.Errorf("/me/places/%s: %w", p, err)
			}
		}
		for _, p := range []string{s.virt.Slug, s.live.Slug} {
			if p == "" {
				continue
			}
			if err := expect(f.as(s.sofia, http.MethodGet, "/api/me/events/"+p, nil), http.StatusNotFound, ""); err != nil {
				return "", fmt.Errorf("/me/events/%s: %w", p, err)
			}
		}
		return "páginas → 404, /me → 404", nil
	})
	f.r.step("37b", "sin restos \"Smoke N2\" de corridas anteriores", ownerN2Admin, func() (string, error) {
		n := 0
		for _, kind := range []string{"place", "event"} {
			r := f.as(s.admin, http.MethodGet, "/api/admin/items?kind="+kind+"&limit=50&q="+url.QueryEscape(strings.TrimSpace(n2Prefix)), nil)
			if err := expect(r, http.StatusOK, ""); err != nil {
				return "", err
			}
			var out struct {
				Items []adminItem `json:"items"`
			}
			if err := r.decode(&out); err != nil {
				return r.summary(), err
			}
			for _, it := range out.Items {
				// Solo lo que creó el smoke: prefijo propio y dueña Sofía.
				if it.Deleted || it.OwnerName != n2Sofia || !strings.HasPrefix(it.Name, n2Prefix) {
					continue
				}
				r := f.as(s.admin, http.MethodPost, "/api/admin/"+kind+"s/"+it.ID+"/delete", map[string]any{"reason": n2DelReason})
				if err := expect(r, http.StatusOK, ""); err != nil {
					return "", fmt.Errorf("%s: %w", it.Name, err)
				}
				n++
			}
		}
		return fmt.Sprintf("%d restos eliminados", n), nil
	})
}

// n2CreateEvent crea un evento presencial de Sofía en Medellín, en 3 días.
func (f *flow) n2CreateEvent(s *n2State, title string, ev *eventEd) resp {
	loc, err := time.LoadLocation("America/Bogota")
	if err != nil {
		loc = time.FixedZone("COT", -5*3600)
	}
	start := time.Now().In(loc).Add(72 * time.Hour).Truncate(time.Hour)
	r := f.as(s.sofia, http.MethodPost, "/api/me/events", map[string]any{
		"title": title, "citySlug": n2City, "locationKind": "in_person", "timezone": "America/Bogota",
		"startsAt": start.Format(time.RFC3339), "endsAt": start.Add(2 * time.Hour).Format(time.RFC3339),
	})
	if r.Err == nil && r.Status == http.StatusCreated {
		if err := r.decode(ev); err == nil && ev.ID != "" {
			s.created = append(s.created, n2Target{kind: "events", id: ev.ID, name: title})
		}
	}
	return r
}

// n2Upload sube una foto JPEG generada (distinta según seed) como person.
func (f *flow) n2Upload(person, path string, seed int) (resp, error) {
	body, err := fileBody("file", "foto.jpg", makePlaceJPEG(seed))
	if err != nil {
		return resp{}, err
	}
	return f.as(person, http.MethodPost, path, body), nil
}

// n2Listed dice si slug aparece en el listado público de lugares de la
// ciudad (con type=pathSegment si no es vacío).
func (f *flow) n2Listed(slug, pathSegment string) (bool, resp, error) {
	path := "/api/public/cities/" + n2City + "/places?limit=48"
	if pathSegment != "" {
		path += "&type=" + url.QueryEscape(pathSegment)
	}
	r := f.get(path, "")
	if err := expect(r, http.StatusOK, ""); err != nil {
		return false, r, err
	}
	var out struct {
		Places []struct {
			Slug string `json:"slug"`
		} `json:"places"`
		Total int `json:"total"`
	}
	if err := r.decode(&out); err != nil {
		return false, r, err
	}
	for _, p := range out.Places {
		if p.Slug == slug {
			return true, r, nil
		}
	}
	return false, r, nil
}

// makePlaceJPEG genera una foto de 480×320 con un degradado que cambia
// según seed.
func makePlaceJPEG(seed int) []byte {
	const w, h = 480, 320
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	shift := (seed * 37) % 256
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{
				R: uint8((x*255/w + shift) % 256), //nolint:gosec // acotado a 0..255
				G: uint8((y * 255 / h) % 256),     //nolint:gosec // acotado a 0..255
				B: uint8((x + y + 2*shift) % 256), //nolint:gosec // acotado a 0..255
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85})
	return buf.Bytes()
}

// expectUpload: subir una foto responde el Editable con 201 (crea la foto);
// también se acepta 200.
func expectUpload(r resp) error {
	if r.Err == nil && r.Status == http.StatusOK {
		return nil
	}
	return expect(r, http.StatusCreated, "")
}
