package demo

import "strconv"

// Datos de los locales de ejemplo. Todos los nombres son ficticios.
// Precios en centavos: $28.000 = 2_800_000. Las tarifas son de ejemplo y
// deben validarse con un contador antes de usarse con clientes reales.

type storeSpec struct {
	Slug           string
	Name           string
	BusinessType   string // solo define valores iniciales y textos
	Preset         string
	DefaultTaxBps  int32
	HasPreparation bool
	AcceptsTips    bool
	Points         []pointSpec
	Categories     []categorySpec
}

type pointSpec struct {
	Label       string
	Kind        string // table | bar | counter | storefront
	Fulfillment string // serve | pickup
}

type categorySpec struct {
	Name     string
	Products []productSpec
}

type productSpec struct {
	Name          string
	Description   string
	PriceCents    int64
	Image         string // archivo en frontend/public/images/demo/
	SKU           string
	TaxBps        *int32 // nil = la del local
	AgeRestricted bool
	SoldOut       bool
	Groups        []groupSpec
}

type groupSpec struct {
	Name      string
	Min, Max  int32
	Modifiers []modifierSpec
}

type modifierSpec struct {
	Name       string
	PriceCents int64
}

func pesos(p int64) int64 { return p * 100 }

func bps(v int32) *int32 { return &v }

func tables(n int) []pointSpec {
	out := make([]pointSpec, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, pointSpec{Label: "Mesa " + strconv.Itoa(i), Kind: "table", Fulfillment: "serve"})
	}
	return out
}

var pizzaSize = groupSpec{Name: "Tamaño", Min: 1, Max: 1, Modifiers: []modifierSpec{
	{"Personal", 0}, {"Mediana", pesos(8_000)}, {"Familiar", pesos(16_000)},
}}

var pizzaExtras = groupSpec{Name: "Adiciones", Min: 0, Max: 3, Modifiers: []modifierSpec{
	{"Champiñones", pesos(4_000)}, {"Aceitunas", pesos(3_000)},
	{"Tocineta", pesos(5_000)}, {"Queso extra", pesos(4_500)},
}}

// Stores son los tres locales de la demo.
var stores = []storeSpec{
	{
		Slug: "demo-pizzeria", Name: "Horno del Barrio", BusinessType: "restaurant",
		Preset: "horno", DefaultTaxBps: 800, HasPreparation: true, AcceptsTips: true,
		Points: tables(6),
		Categories: []categorySpec{
			{Name: "Pizzas", Products: []productSpec{
				{Name: "Margarita", Description: "Tomate, mozzarella y albahaca fresca.", PriceCents: pesos(28_000), Image: "pizza-margarita.svg", Groups: []groupSpec{pizzaSize, pizzaExtras}},
				{Name: "Pepperoni", Description: "Mozzarella y pepperoni horneado hasta quedar crocante.", PriceCents: pesos(32_000), Image: "pizza-pepperoni.svg", Groups: []groupSpec{pizzaSize, pizzaExtras}},
				{Name: "Hawaiana", Description: "Jamón y piña asada.", PriceCents: pesos(31_000), Image: "pizza-hawaiana.svg", Groups: []groupSpec{pizzaSize, pizzaExtras}},
				{Name: "Cuatro quesos", Description: "Mozzarella, azul, parmesano y campesino.", PriceCents: pesos(35_000), Image: "pizza-cuatro-quesos.svg", SoldOut: true, Groups: []groupSpec{pizzaSize}},
			}},
			{Name: "Entradas", Products: []productSpec{
				{Name: "Pan de ajo", Description: "Seis porciones con mantequilla de ajo y perejil.", PriceCents: pesos(12_000), Image: "pan-de-ajo.svg"},
				{Name: "Alitas", Description: "Ocho alitas con la salsa que elijas.", PriceCents: pesos(22_000), Image: "alitas.svg", Groups: []groupSpec{
					{Name: "Salsa", Min: 1, Max: 1, Modifiers: []modifierSpec{{"BBQ", 0}, {"Miel mostaza", 0}, {"Picante", 0}}},
				}},
			}},
			{Name: "Bebidas", Products: []productSpec{
				{Name: "Limonada de coco", Description: "Natural, 400 ml.", PriceCents: pesos(9_000), Image: "limonada.svg"},
				{Name: "Gaseosa", Description: "Lata de 350 ml.", PriceCents: pesos(5_000), Image: "gaseosa.svg", Groups: []groupSpec{
					{Name: "Sabor", Min: 1, Max: 1, Modifiers: []modifierSpec{{"Cola", 0}, {"Naranja", 0}, {"Limón", 0}}},
				}},
				{Name: "Cerveza artesanal", Description: "Rubia de la casa, 330 ml.", PriceCents: pesos(12_000), Image: "cerveza.svg", AgeRestricted: true},
			}},
		},
	},
	{
		Slug: "demo-bar", Name: "La Esquina Verde", BusinessType: "bar",
		Preset: "barra", DefaultTaxBps: 800, HasPreparation: true, AcceptsTips: true,
		Points: append([]pointSpec{{Label: "Barra", Kind: "bar", Fulfillment: "pickup"}}, tables(4)...),
		Categories: []categorySpec{
			{Name: "Cocteles", Products: []productSpec{
				{Name: "Mojito", Description: "Ron blanco, hierbabuena, limón y soda.", PriceCents: pesos(26_000), AgeRestricted: true},
				{Name: "Paloma", Description: "Tequila, toronja y un toque de sal.", PriceCents: pesos(28_000), AgeRestricted: true, Groups: []groupSpec{
					{Name: "Estilo", Min: 1, Max: 1, Modifiers: []modifierSpec{{"Clásica", 0}, {"Frozen", pesos(3_000)}}},
				}},
				{Name: "Gin tonic", Description: "Con pepino y pimienta rosada.", PriceCents: pesos(30_000), AgeRestricted: true, Groups: []groupSpec{
					{Name: "Ginebra", Min: 1, Max: 1, Modifiers: []modifierSpec{{"De la casa", 0}, {"Premium", pesos(8_000)}}},
				}},
			}},
			{Name: "Cervezas", Products: []productSpec{
				{Name: "Lager nacional", Description: "Botella de 330 ml.", PriceCents: pesos(9_000), AgeRestricted: true},
				{Name: "IPA artesanal", Description: "Amarga y cítrica, 330 ml.", PriceCents: pesos(15_000), AgeRestricted: true},
				{Name: "Michelada", Description: "Tu cerveza con limón, sal y salsas.", PriceCents: pesos(13_000), AgeRestricted: true, Groups: []groupSpec{
					{Name: "Cerveza", Min: 1, Max: 1, Modifiers: []modifierSpec{{"Lager nacional", 0}, {"IPA artesanal", pesos(6_000)}}},
				}},
			}},
			{Name: "Sin alcohol", Products: []productSpec{
				{Name: "Soda de frutos rojos", Description: "Hecha en casa.", PriceCents: pesos(12_000)},
				{Name: "Agua con gas", Description: "Botella de 500 ml.", PriceCents: pesos(6_000)},
			}},
			{Name: "Para picar", Products: []productSpec{
				{Name: "Papas rústicas", Description: "Con alioli de la casa.", PriceCents: pesos(15_000)},
				{Name: "Nachos", Description: "Con queso fundido, pico de gallo y guacamole.", PriceCents: pesos(24_000)},
			}},
		},
	},
	{
		// Sin mesas, propina ni preparación: un solo QR en la entrada.
		Slug: "demo-papeleria", Name: "Papelería El Lápiz", BusinessType: "store",
		Preset: "vitrina", DefaultTaxBps: 1900, HasPreparation: false, AcceptsTips: false,
		Points: []pointSpec{{Label: "Local", Kind: "storefront", Fulfillment: "pickup"}},
		Categories: []categorySpec{
			{Name: "Cuadernos", Products: []productSpec{
				{Name: "Cuaderno argollado", Description: "100 hojas, tapa dura.", PriceCents: pesos(14_500), Image: "cuaderno-argollado.svg", SKU: "CUA-100", TaxBps: bps(0), Groups: []groupSpec{
					{Name: "Tipo de hoja", Min: 1, Max: 1, Modifiers: []modifierSpec{{"Cuadriculado", 0}, {"Rayado", 0}, {"Ferrocarril", 0}}},
				}},
				{Name: "Cuaderno cosido", Description: "50 hojas cuadriculadas.", PriceCents: pesos(5_500), Image: "cuaderno-cosido.svg", SKU: "CUA-050", TaxBps: bps(0)},
			}},
			{Name: "Escritura", Products: []productSpec{
				{Name: "Esferos x3", Description: "Punta fina, tinta de secado rápido.", PriceCents: pesos(6_000), Image: "esferos.svg", SKU: "ESF-003", Groups: []groupSpec{
					{Name: "Color de tinta", Min: 1, Max: 1, Modifiers: []modifierSpec{{"Negro", 0}, {"Azul", 0}, {"Rojo", 0}}},
				}},
				{Name: "Lápiz HB", Description: "Con borrador.", PriceCents: pesos(1_500), Image: "lapiz.svg", SKU: "LAP-HB"},
				{Name: "Resaltadores x4", Description: "Amarillo, verde, rosado y naranja.", PriceCents: pesos(12_000), Image: "resaltadores.svg", SKU: "RES-004"},
			}},
			{Name: "Oficina", Products: []productSpec{
				{Name: "Carpeta legajadora", Description: "Tamaño oficio, con gancho.", PriceCents: pesos(3_500), Image: "carpeta.svg", SKU: "CAR-OFI"},
				{Name: "Cinta transparente", Description: "Rollo de 40 m.", PriceCents: pesos(4_000), Image: "cinta.svg", SKU: "CIN-040"},
				{Name: "Tijeras", Description: "Punta roma, 13 cm.", PriceCents: pesos(8_500), Image: "tijeras.svg", SKU: "TIJ-013"},
			}},
		},
	},
}

// emptyStore sirve para ver el estado "catálogo vacío" (make seed ARGS=empty).
var emptyStore = storeSpec{
	Slug: "demo-vacio", Name: "Local en preparación", BusinessType: "other",
	Preset: "vitrina", DefaultTaxBps: 0, HasPreparation: false,
	Points: []pointSpec{{Label: "Local", Kind: "storefront", Fulfillment: "pickup"}},
}
