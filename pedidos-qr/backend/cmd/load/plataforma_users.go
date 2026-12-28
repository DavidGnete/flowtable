package main

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

//nolint:gosec // simulación, no seguridad
func randInt64(n int64) int64 {
	if n <= 0 {
		return 0
	}
	return rand.Int64N(n)
}

//nolint:gosec // simulación, no seguridad
func chance(p float64) bool { return rand.Float64() < p }

//nolint:gosec // simulación, no seguridad
func pick[T any](s []T) T { return s[rand.IntN(len(s))] }

var platColors = []string{"green", "wine", "blue", "yellow", "sky"}

// ---------- Visitantes ----------

// card es lo que importa de PlaceCard y EventCard.
type card struct {
	Slug  string    `json:"slug"`
	Photo *photoRef `json:"photo"`
}

// photoRef es una foto pública (Photo de N1.3).
type photoRef struct {
	Key string `json:"key"`
}

// checkPublic revisa que nada de la prueba que ya era invisible cuando
// empezó la petición salga en una respuesta pública.
func (p *plat) checkPublic(where string, start time.Time, slugs ...string) {
	for _, s := range slugs {
		it := p.reg.get(s)
		if it == nil {
			continue
		}
		if bad, why := it.invisibleBefore(start); bad {
			p.problem("algo "+why+" sale en público", where+": "+s)
		}
	}
}

// visitor es un visitante anónimo: ciudad, lista de lugares (a veces por
// tipo), eventos, una página, sus fotos y de vez en cuando descubrir, el
// sitemap y las páginas de Next.
func (p *plat) visitor(ctx context.Context, i int) {
	w := p.visitorWho(i)
	city := p.o.city
	for ctx.Err() == nil {
		p.call(ctx, pRegion, http.MethodGet, "/api/public/regions/"+city, nil, w, tRead)

		var slugs []string
		var photos []string
		path := "/api/public/cities/" + city + "/places?limit=24"
		if chance(0.6) {
			path += "&type=" + url.QueryEscape(pick(p.types).PathSegment)
		}
		start := time.Now()
		if r, k := p.call(ctx, pPlaces, http.MethodGet, path, nil, w, tRead); k == kOK {
			var out struct {
				Places []card `json:"places"`
			}
			if r.decode(&out) != nil {
				p.problem("lista de lugares ilegible", r.summary())
			}
			for _, c := range out.Places {
				slugs = append(slugs, c.Slug)
				if c.Photo != nil {
					photos = append(photos, c.Photo.Key)
				}
			}
			p.checkPublic("lista de lugares", start, slugs...)
		}

		if chance(0.5) {
			start := time.Now()
			if r, k := p.call(ctx, pEvents, http.MethodGet, "/api/public/cities/"+city+"/events?limit=24", nil, w, tRead); k == kOK {
				var out struct {
					Events []card `json:"events"`
				}
				if r.decode(&out) != nil {
					p.problem("lista de eventos ilegible", r.summary())
				}
				var ev []string
				for _, c := range out.Events {
					ev = append(ev, c.Slug)
					if c.Photo != nil {
						photos = append(photos, c.Photo.Key)
					}
				}
				p.checkPublic("lista de eventos", start, ev...)
				slugs = append(slugs, ev...)
			}
		}

		// Una página: casi siempre de la lista; a veces una de la prueba al
		// azar, que puede estar oculta o eliminada y debe dar 404.
		slug := ""
		if it := p.reg.random(); it != nil && (len(slugs) == 0 || chance(0.3)) {
			slug = it.slug
		} else if len(slugs) > 0 {
			slug = pick(slugs)
		}
		if slug != "" {
			start := time.Now()
			r, k := p.call(ctx, pPage, http.MethodGet, "/api/public/cities/"+city+"/pages/"+url.PathEscape(slug), nil, w, tRead, "404")
			if k == kOK {
				p.checkPublic("página", start, slug)
				var out struct {
					Place *struct {
						Photos []photoRef `json:"photos"`
					} `json:"place"`
					Event *struct {
						Photos []photoRef `json:"photos"`
					} `json:"event"`
				}
				if r.decode(&out) == nil {
					var ph []photoRef
					if out.Place != nil {
						ph = out.Place.Photos
					} else if out.Event != nil {
						ph = out.Event.Photos
					}
					if len(ph) > 3 {
						p.problem("página pública con más de 3 fotos", slug)
					}
					for _, c := range ph {
						photos = append(photos, c.Key)
					}
				}
			}
		}

		// Fotos (solo las subidas: las de demo las sirve Next).
		for n, key := range photos {
			if n >= 2 {
				break
			}
			if strings.HasPrefix(key, "stores/") || strings.HasPrefix(key, "events/") {
				// 404: la foto pudo borrarse entre la lista y la imagen.
				p.call(ctx, pImage, http.MethodGet, "/api/public/images/"+key, nil, w, tRead, "404")
			}
		}

		if chance(0.2) {
			start := time.Now()
			if r, k := p.call(ctx, pDiscover, http.MethodGet, "/api/public/discover?limit=8", nil, w, tRead); k == kOK {
				var out struct {
					Events      []card `json:"events"`
					PlaceGroups []struct {
						Places []card `json:"places"`
					} `json:"placeGroups"`
				}
				if r.decode(&out) == nil {
					var s []string
					for _, c := range out.Events {
						s = append(s, c.Slug)
					}
					for _, g := range out.PlaceGroups {
						for _, c := range g.Places {
							s = append(s, c.Slug)
						}
					}
					p.checkPublic("descubrir", start, s...)
				}
			}
		}
		if chance(0.05) {
			start := time.Now()
			if r, k := p.call(ctx, pSitemap, http.MethodGet, "/api/public/sitemap", nil, w, tRead); k == kOK {
				p.checkPublic("sitemap", start, sitemapSlugs(r, city)...)
			}
		}

		if p.web && chance(0.3) {
			switch x := rand.Float64(); { //nolint:gosec // simulación
			case x < 0.25:
				p.call(ctx, wHome, http.MethodGet, "/", nil, w, tWeb)
			case x < 0.55:
				p.call(ctx, wCity, http.MethodGet, "/"+city, nil, w, tWeb)
			case x < 0.95 && slug != "":
				p.call(ctx, wPage, http.MethodGet, "/"+city+"/"+url.PathEscape(slug), nil, w, tWeb, "404")
			default:
				p.call(ctx, wSitemap, http.MethodGet, "/sitemap.xml", nil, w, tWeb)
			}
		}
		p.sleep(ctx, think(p.o.visitThink))
	}
}

// sitemapSlugs son las rutas /ciudad/slug del sitemap de la API.
func sitemapSlugs(r resp, city string) []string {
	var out struct {
		Entries []struct {
			Path string `json:"path"`
		} `json:"entries"`
	}
	if r.decode(&out) != nil {
		return nil
	}
	var s []string
	for _, e := range out.Entries {
		if rest, ok := strings.CutPrefix(e.Path, "/"+city+"/"); ok && !strings.Contains(rest, "/") {
			s = append(s, rest)
		}
	}
	return s
}

// ---------- Dueños ----------

// ownerLoop es una persona que arma y cuida sus lugares y eventos: crea
// (hasta los topes de 20 y 50 y 10 por minuto), sube fotos, edita, publica,
// despublica y lee su panel. Cada tanto intenta tocar lo ajeno o entrar a
// /admin, y revisa que el servidor lo frene.
func (p *plat) ownerLoop(ctx, stageCtx context.Context, ow *persona) {
	for stageCtx.Err() == nil {
		switch x := rand.Float64(); { //nolint:gosec // simulación
		case x < 0.12:
			p.createPlace(ctx, ow)
		case x < 0.22:
			p.createEvent(ctx, ow)
		case x < 0.34:
			p.readPanel(ctx, ow)
		case x < 0.37:
			p.foreign(ctx, ow)
		case x < 0.39:
			p.call(ctx, oNotAdmin, http.MethodGet, "/api/admin/items?limit=5", nil, ow.who(), "", "403 FORBIDDEN")
		default:
			p.workOnItem(ctx, ow)
		}
		p.sleep(stageCtx, think(p.o.ownerThink))
	}
}

// update guarda lo que respondió el servidor sobre it.
func (p *plat) update(it *item, r resp, what string) {
	var e editable
	if r.decode(&e) != nil || e.Slug == "" {
		return
	}
	it.mu.Lock()
	defer it.mu.Unlock()
	if e.Slug != it.slug {
		p.problem("la ruta cambió al editar", it.slug+" → "+e.Slug+" ("+what+")")
	}
	if len(e.Photos) > 3 {
		p.problem("más de 3 fotos", fmt.Sprintf("%s tiene %d", it.slug, len(e.Photos)))
	}
	it.photos = it.photos[:0]
	for _, ph := range e.Photos {
		it.photos = append(it.photos, ph.ID)
	}
	it.status = e.Status
}

func (p *plat) createPlace(ctx context.Context, ow *persona) {
	had := live(ow.places)
	ow.seq++
	name := fmt.Sprintf("%s P%03d L%03d %s", platNamePrefix, ow.idx, ow.seq, p.run)
	if chance(0.15) {
		// Muchas personas con el mismo nombre a la vez: el servidor debe
		// dar rutas -2, -3… sin chocar ni responder 500.
		name = fmt.Sprintf("%s Mismo nombre %s", platNamePrefix, p.run)
	}
	r, k := p.call(ctx, oCreatePlace, http.MethodPost, "/api/me/places", map[string]any{
		"name": name, "typeSlug": pick(p.types).Slug, "citySlug": p.o.city, "color": pick(platColors),
	}, ow.who(), tWrite, "409 LIMIT_REACHED")
	if k != kOK {
		return
	}
	if had >= 20 {
		p.problem("tope de 20 lugares superado", ow.name)
	}
	p.adopt(ow, "place", r)
}

func (p *plat) createEvent(ctx context.Context, ow *persona) {
	had := live(ow.events)
	ow.seq++
	title := fmt.Sprintf("%s P%03d E%03d %s", platNamePrefix, ow.idx, ow.seq, p.run)
	if chance(0.15) {
		title = fmt.Sprintf("%s Evento compartido %s", platNamePrefix, p.run)
	}
	starts := time.Now().Add(time.Duration(24+randInt64(24*30)) * time.Hour).Truncate(time.Hour)
	body := map[string]any{
		"title": title, "citySlug": p.o.city, "timezone": "America/Bogota",
		"startsAt": starts.Format(time.RFC3339), "endsAt": starts.Add(3 * time.Hour).Format(time.RFC3339),
		"locationKind": "in_person", "color": pick(platColors),
	}
	virtual := chance(0.3)
	if virtual {
		body["locationKind"] = "virtual"
		body["joinUrl"] = "https://meet.example.com/carga-" + p.run
	}
	r, k := p.call(ctx, oCreateEvent, http.MethodPost, "/api/me/events", body, ow.who(), tWrite, "409 LIMIT_REACHED")
	if k != kOK {
		return
	}
	if had >= 50 {
		p.problem("tope de 50 eventos superado", ow.name)
	}
	it := p.adopt(ow, "event", r)
	if it == nil {
		return
	}
	// Lo que pide publicar: descripción de 20+ caracteres y dirección.
	patch := map[string]any{
		"description": "Evento de la prueba de carga: datos ficticios, se borra al terminar.",
		"hostName":    ow.name,
	}
	if !virtual {
		patch["address"] = "Calle 10 # 43-12, Medellín"
		patch["venueName"] = "Salón de pruebas"
	}
	r, k = p.call(ctx, oEdit, http.MethodPatch, it.path(), patch, ow.who(), tWrite, it.ownerExpected()...)
	if k == kOK {
		p.update(it, r, "editar")
		it.mu.Lock()
		it.ready = true
		it.mu.Unlock()
	}
}

// adopt guarda el lugar o evento recién creado.
func (p *plat) adopt(ow *persona, kind string, r resp) *item {
	var e editable
	if r.decode(&e) != nil || e.Slug == "" || e.ID == "" {
		p.problem("respuesta de crear incompleta", r.summary())
		return nil
	}
	it := &item{kind: kind, id: e.ID, slug: e.Slug, owner: ow.idx, status: e.Status, ready: kind == "place"}
	it.markInvisible("en borrador")
	if old := p.reg.add(it); old != nil {
		p.problem("ruta repetida", fmt.Sprintf("%s: %s (de %d) y %s (de %d)", e.Slug, old.id, old.owner, e.ID, ow.idx))
		return nil
	}
	if kind == "event" {
		ow.events = append(ow.events, it)
	} else {
		ow.places = append(ow.places, it)
	}
	return it
}

// workOnItem hace algo con uno de sus lugares o eventos.
func (p *plat) workOnItem(ctx context.Context, ow *persona) {
	all := append(append([]*item{}, ow.places...), ow.events...)
	if len(all) == 0 {
		p.createPlace(ctx, ow)
		return
	}
	it := pick(all)
	it.mu.Lock()
	photos, status, ready, gone := len(it.photos), it.status, it.ready, it.deleted
	it.mu.Unlock()
	if gone {
		// Lo eliminó el admin: debe dar 404 y no salir en su panel.
		if _, k := p.call(ctx, oGet, http.MethodGet, it.path(), nil, ow.who(), "", "404"); k == kOK {
			p.problem("algo eliminado sigue abierto en /me", it.slug)
		}
		return
	}
	w := ow.who()
	switch x := rand.Float64(); { //nolint:gosec // simulación
	case x < 0.30 && photos < 3, x < 0.05:
		// Con 3 fotos, la cuarta debe dar 409 PHOTO_LIMIT.
		body, ct, err := photoBody(pick(p.imgs), "Foto de prueba de carga")
		if err != nil {
			return
		}
		start := time.Now()
		r := p.c.doRaw(ctx, http.MethodPost, it.path()+"/photos", ct, bytes.NewReader(body), w)
		r, k := p.record(ctx, oUpload, r, start, tWrite, it.ownerExpected("409 PHOTO_LIMIT"))
		if k == kOK {
			if photos >= 3 {
				p.problem("subió una cuarta foto", it.slug)
			}
			p.update(it, r, "subir foto")
		}
	case x < 0.40 && photos > 0:
		it.mu.Lock()
		id := pick(it.photos)
		it.mu.Unlock()
		r, k := p.call(ctx, oDelPhoto, http.MethodDelete, it.path()+"/photos/"+id, nil, w, tWrite,
			it.ownerExpected("409 LAST_PHOTO", "404 PHOTO_NOT_FOUND")...)
		if k == kOK {
			p.update(it, r, "borrar foto")
		}
	case x < 0.55:
		patch := map[string]any{
			"color":       pick(platColors),
			"description": fmt.Sprintf("Descripción de prueba de carga, versión %d. Datos ficticios.", randInt64(1000)),
		}
		if it.kind == "place" {
			patch["address"] = fmt.Sprintf("Carrera %d # %d-%d, Medellín", 30+randInt64(50), randInt64(99), randInt64(99))
			if chance(0.3) {
				// Renombrar no cambia la ruta.
				patch["name"] = fmt.Sprintf("%s P%03d renombrado %d %s", platNamePrefix, ow.idx, randInt64(1000), p.run)
			}
		}
		r, k := p.call(ctx, oEdit, http.MethodPatch, it.path(), patch, w, tWrite, it.ownerExpected()...)
		if k == kOK {
			p.update(it, r, "editar")
		}
	case x < 0.62 && it.kind == "place":
		var hours []map[string]any
		for d := 1; d <= 7; d++ {
			ranges := []map[string]string{{"opens": "08:00", "closes": "18:00"}}
			if d == 7 {
				ranges = []map[string]string{}
			}
			hours = append(hours, map[string]any{"weekday": d, "ranges": ranges})
		}
		r, k := p.call(ctx, oHours, http.MethodPut, it.path()+"/hours", map[string]any{"hours": hours}, w, tWrite, it.ownerExpected()...)
		if k == kOK {
			p.update(it, r, "horario")
		}
	case x < 0.82 && status != "published":
		exp := it.ownerExpected()
		if photos == 0 || !ready {
			exp = append(exp, "422 NOT_READY")
		}
		// Desde que se pide publicar puede verse: se deja de revisar.
		it.mu.Lock()
		prev, prevWhy := it.invisibleSince, it.why
		it.invisibleSince = time.Time{}
		it.mu.Unlock()
		r, k := p.call(ctx, oPublish, http.MethodPost, it.path()+"/publish", nil, w, tWrite, exp...)
		if k == kOK {
			p.update(it, r, "publicar")
			return
		}
		if r.Err == nil {
			// No se publicó: sigue invisible desde antes.
			it.mu.Lock()
			if it.invisibleSince.IsZero() || prev.Before(it.invisibleSince) {
				it.invisibleSince, it.why = prev, prevWhy
			}
			it.mu.Unlock()
		}
	case x < 0.90 && status == "published":
		r, k := p.call(ctx, oUnpublish, http.MethodPost, it.path()+"/unpublish", nil, w, tWrite, it.ownerExpected()...)
		if k == kOK {
			p.update(it, r, "despublicar")
			it.mu.Lock()
			it.markInvisible("despublicado")
			it.mu.Unlock()
		}
	default:
		r, k := p.call(ctx, oGet, http.MethodGet, it.path(), nil, w, "", it.ownerExpected()...)
		if k == kOK {
			p.update(it, r, "ver")
		}
	}
}

// readPanel lee sus listas de /me y revisa el aislamiento y los topes.
func (p *plat) readPanel(ctx context.Context, ow *persona) {
	for _, kind := range []string{"places", "events"} {
		start := time.Now()
		r, k := p.call(ctx, oList, http.MethodGet, "/api/me/"+kind, nil, ow.who(), "")
		if k != kOK {
			continue
		}
		var out map[string][]struct {
			Slug   string `json:"slug"`
			Status string `json:"status"`
		}
		if r.decode(&out) != nil {
			p.problem("panel ilegible", r.summary())
			continue
		}
		rows := out[kind]
		limit, mine := 20, ow.places
		if kind == "events" {
			limit, mine = 50, ow.events
		}
		if len(rows) > limit {
			p.problem(fmt.Sprintf("más de %d %s en /me", limit, kind), fmt.Sprintf("%s: %d", ow.name, len(rows)))
		}
		seen := map[string]bool{}
		for _, row := range rows {
			seen[row.Slug] = true
			it := p.reg.get(row.Slug)
			if it == nil {
				continue
			}
			if it.owner != ow.idx {
				p.problem("algo de otra persona en /me", fmt.Sprintf("%s ve %s (de la persona %d)", ow.name, row.Slug, it.owner))
				continue
			}
			it.mu.Lock()
			if it.deleted && it.deletedAt.Before(start) {
				p.problem("algo eliminado sigue en /me", row.Slug)
			}
			it.mu.Unlock()
		}
		// Todo lo suyo que no está eliminándose debe estar.
		for _, it := range mine {
			it.mu.Lock()
			gone := it.deleting || it.deleted
			it.mu.Unlock()
			if !gone && !seen[it.slug] {
				p.problem("algo creado no aparece en su /me", ow.name+": "+it.slug)
			}
		}
	}
}

// foreign intenta ver o editar un lugar o evento de otra persona: debe dar 404.
func (p *plat) foreign(ctx context.Context, ow *persona) {
	it := p.reg.randomNotOf(ow.idx)
	if it == nil {
		return
	}
	if chance(0.5) {
		_, k := p.call(ctx, oForeign, http.MethodGet, it.path(), nil, ow.who(), "", "404")
		if k == kOK {
			p.problem("una persona ve lo de otra", ow.name+" → "+it.slug)
		}
		return
	}
	_, k := p.call(ctx, oForeign, http.MethodPatch, it.path(), map[string]any{"description": "Esto no debería guardarse."}, ow.who(), "", "404")
	if k == kOK {
		p.problem("una persona editó lo de otra", ow.name+" → "+it.slug)
	}
}

// ---------- Admin ----------

// adminLoop lista /admin/items con búsqueda y de vez en cuando oculta,
// reactiva o elimina algo creado por la prueba (nunca lo ajeno).
func (p *plat) adminLoop(ctx, stageCtx context.Context) {
	w := p.admin.who()
	for stageCtx.Err() == nil {
		kind := "place"
		if chance(0.4) {
			kind = "event"
		}
		q := "?kind=" + kind + "&q=" + url.QueryEscape(platNamePrefix) + "&limit=50"
		if chance(0.3) {
			q += "&status=" + pick([]string{"published", "suspended", "draft"})
		}
		start := time.Now()
		if r, k := p.call(ctx, aList, http.MethodGet, "/api/admin/items"+q, nil, w, ""); k == kOK {
			var out struct {
				Items []struct {
					Slug    string `json:"slug"`
					Deleted bool   `json:"deleted"`
				} `json:"items"`
			}
			if r.decode(&out) != nil {
				p.problem("lista de admin ilegible", r.summary())
			}
			for _, row := range out.Items {
				if it := p.reg.get(row.Slug); it != nil {
					it.mu.Lock()
					if it.deleted && it.deletedAt.Before(start) {
						p.problem("algo eliminado sale en la lista del admin (sin deleted=true)", row.Slug)
					}
					it.mu.Unlock()
				}
			}
		}
		if chance(0.1) {
			p.call(ctx, aLog, http.MethodGet, "/api/admin/actions?limit=50", nil, w, "")
		}
		if chance(0.35) {
			p.moderate(ctx, w)
		}
		p.sleep(stageCtx, think(1500*time.Millisecond))
	}
}

// moderate oculta, reactiva o elimina un item de la prueba al azar.
func (p *plat) moderate(ctx context.Context, w who) {
	it := p.reg.random()
	if it == nil {
		return
	}
	it.mu.Lock()
	if it.deleting {
		it.mu.Unlock()
		return
	}
	action := "hide"
	switch {
	case it.hidden:
		action = "unhide"
	case chance(0.12):
		action = "delete"
		it.deleting = true
	default:
		it.hidden = true
	}
	it.modAt = time.Now()
	it.mu.Unlock()

	reason := map[string]any{"reason": "Prueba de carga: moderación automática"}
	switch action {
	case "hide":
		r, k := p.call(ctx, aMod, http.MethodPost, it.adminPath("hide"), reason, w, tWrite)
		it.mu.Lock()
		if k == kOK {
			it.markInvisible("oculto por el admin")
			it.status = "suspended"
		} else if r.Err == nil {
			it.hidden = false
		}
		it.modAt = time.Now()
		it.mu.Unlock()
	case "unhide":
		r, k := p.call(ctx, aMod, http.MethodPost, it.adminPath("unhide"), nil, w, tWrite, "409 NOT_HIDDEN")
		it.mu.Lock()
		if k == kOK || (r.Err == nil && r.errCode() == "NOT_HIDDEN") {
			it.hidden = false
			it.status = "draft" // reactivar deja en borrador: sigue invisible
		}
		it.modAt = time.Now()
		it.mu.Unlock()
	case "delete":
		r, k := p.call(ctx, aDelete, http.MethodPost, it.adminPath("delete"), reason, w, tWrite)
		it.mu.Lock()
		if k == kOK {
			it.deleted, it.deletedAt = true, time.Now()
			it.markInvisible("eliminado")
		} else if r.Err == nil {
			it.deleting = false
		}
		it.modAt = time.Now()
		it.mu.Unlock()
	}
}

// ---------- Revisión final ----------

// publicSweep recorre, ya sin carga, las listas públicas completas y el
// sitemap, y las compara con lo que dice la base de cada item de la prueba.
func (p *plat) publicSweep(ctx context.Context, pool *pgxpool.Pool) []string {
	visible, err := testVisibility(ctx, pool)
	if err != nil {
		return []string{"no se pudo leer la visibilidad en la base: " + err.Error()}
	}
	w := p.admin.who()
	w.headers = nil
	seen := map[string]bool{}
	var out []string
	for _, kind := range []string{"places", "events"} {
		for offset := 0; offset < 50_000; offset += 48 {
			r := p.c.do(ctx, http.MethodGet, fmt.Sprintf("/api/public/cities/%s/%s?limit=48&offset=%d", p.o.city, kind, offset), nil, w)
			if r.Status == http.StatusTooManyRequests {
				time.Sleep(2 * time.Second)
				offset -= 48
				continue
			}
			if r.Status != http.StatusOK {
				return append(out, "no se pudo recorrer la lista pública de "+kind+": "+r.summary())
			}
			var page struct {
				Places []card `json:"places"`
				Events []card `json:"events"`
				Total  int    `json:"total"`
			}
			if r.decode(&page) != nil {
				return append(out, "lista pública ilegible: "+r.summary())
			}
			rows := append(page.Places, page.Events...)
			for _, c := range rows {
				seen[c.Slug] = true
			}
			if len(rows) == 0 || offset+48 >= page.Total {
				break
			}
		}
	}
	r := p.c.do(ctx, http.MethodGet, "/api/public/sitemap", nil, w)
	inSitemap := map[string]bool{}
	if r.Status == http.StatusOK {
		for _, s := range sitemapSlugs(r, p.o.city) {
			inSitemap[s] = true
		}
	} else {
		out = append(out, "no se pudo leer el sitemap: "+r.summary())
	}
	var leaked, missing, leakedMap []string
	for slug, vis := range visible {
		switch {
		case !vis && seen[slug]:
			leaked = append(leaked, slug)
		case vis && !seen[slug]:
			missing = append(missing, slug)
		}
		if !vis && inSitemap[slug] {
			leakedMap = append(leakedMap, slug)
		}
	}
	if len(leaked) > 0 {
		out = append(out, fmt.Sprintf("%d lugares o eventos ocultos, eliminados o en borrador salen en las listas públicas (ej.: %s)", len(leaked), leaked[0]))
	}
	if len(leakedMap) > 0 {
		out = append(out, fmt.Sprintf("%d ocultos, eliminados o en borrador salen en el sitemap (ej.: %s)", len(leakedMap), leakedMap[0]))
	}
	if len(missing) > 0 {
		out = append(out, fmt.Sprintf("%d publicados con foto no salen en las listas públicas (ej.: %s)", len(missing), missing[0]))
	}
	fmt.Printf("  Revisados %d lugares y eventos de la prueba contra las listas públicas completas y el sitemap.\n", len(visible))
	return out
}
