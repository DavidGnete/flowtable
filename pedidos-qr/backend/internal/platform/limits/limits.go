// Package limits reúne los topes por persona de la plataforma (regla 12): un
// solo lugar para leerlos y cambiarlos, en vez de constantes repartidas por
// cada módulo. Los topes por lugar (fotos) siguen en stores.limits.
//
// Los aplica el servidor. Cuentan solo lo que no fue eliminado por un
// administrador: borradores, publicados y ocultos.
package limits

const (
	// PersonPlaces es cuántos lugares puede tener una persona.
	PersonPlaces = 20
	// PersonEvents es cuántos eventos puede tener una persona.
	PersonEvents = 50
	// PersonCreatesPerMinute es cuántos lugares, y aparte cuántos eventos,
	// puede crear una persona por minuto.
	PersonCreatesPerMinute = 10
)
