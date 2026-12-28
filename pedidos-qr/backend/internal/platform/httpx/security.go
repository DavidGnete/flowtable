package httpx

import (
	"mime"
	"net/http"
	"net/url"
	"strings"
)

// securityHeaders pone cabeceras seguras por defecto en toda respuesta de la
// API. Los handlers pueden reemplazar Cache-Control (p. ej. las imágenes).
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// SameOrigin protege las rutas que cambian datos del panel contra peticiones
// enviadas desde otros sitios (CSRF), sin depender del login:
//   - si el navegador dice que la petición viene de otro sitio
//     (Sec-Fetch-Site cross-site o same-site), se rechaza;
//   - si trae Origin, su host debe ser el mismo de la página
//     (X-Forwarded-Host que pone el proxy de Next, o Host);
//   - si trae cuerpo, debe ser JSON o multipart (un <form> de otro sitio
//     solo puede mandar text/plain o urlencoded).
//
// Las peticiones sin Origin ni Sec-Fetch-Site (curl, pruebas) pasan: CSRF es
// un ataque desde un navegador, y los navegadores siempre los mandan.
func SameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
			WriteError(w, http.StatusForbidden, "FORBIDDEN_ORIGIN", "Esta acción solo se puede hacer desde el panel.")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !sameHost(origin, requestHost(r)) {
			WriteError(w, http.StatusForbidden, "FORBIDDEN_ORIGIN", "Esta acción solo se puede hacer desde el panel.")
			return
		}
		if r.ContentLength != 0 && !allowedBodyType(r.Header.Get("Content-Type")) {
			WriteError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Envía los datos como JSON.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requestHost es el host que ve el navegador. Detrás del proxy de Next, Host
// es el de la API y el original viaja en X-Forwarded-Host, que Next y Caddy
// escriben ellos mismos. Esa cabecera solo se cree si la conexión viene de un
// proxy de confianza (RealIP): si alguien llega a la API directo, podría
// poner X-Forwarded-Host igual a su Origin falso y pasar (hallazgo B2).
func requestHost(r *http.Request) string {
	if FromTrustedProxy(r) {
		if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
			return strings.TrimSpace(strings.Split(fh, ",")[0])
		}
	}
	return r.Host
}

func sameHost(origin, host string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, host)
}

func allowedBodyType(ct string) bool {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	return mt == "application/json" || mt == "multipart/form-data"
}
