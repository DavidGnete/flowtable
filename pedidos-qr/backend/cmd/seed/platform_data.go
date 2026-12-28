package main

// Datos de ejemplo de la plataforma (contracts.md N1.6). Todo es ficticio:
// nombres, direcciones, descripciones y horarios. Las coordenadas caen dentro
// de Medellín para que el mapa tenga sentido. Las fotos son ilustraciones
// propias en frontend/public/images/demo/pl-*.svg.

type departmentSpec struct {
	DaneCode  string
	Name      string
	Slug      string
	Summary   string
	Published bool
}

type citySpec struct {
	DaneCode   string
	Department string // dane_code del departamento
	Name       string
	Slug       string
	Summary    string
	CoverKey   string // "" = sin portada
	Lat, Lng   float64
	Published  bool
}

type photoSpec struct {
	Key string
	Alt string
}

// hoursSpec es una franja que se repite en varios días (1 = lunes … 7 = domingo).
// Closes antes de Opens significa que cierra después de medianoche.
type hoursSpec struct {
	Weekdays []int
	Opens    string
	Closes   string
}

// specialDaySpec es una fecha especial a InDays días de hoy (hora de Colombia).
type specialDaySpec struct {
	InDays int
	Closed bool
	Opens  string
	Closes string
	Note   string
}

type placeSpec struct {
	Slug        string
	Name        string
	Type        string // place_types.slug
	Description string
	Address     string
	Lat, Lng    float64
	Color       string
	Photos      []photoSpec
	Hours       []hoursSpec
	SpecialDays []specialDaySpec
}

type eventSpec struct {
	Slug        string
	Title       string
	Description string
	HostName    string
	Place       string // slug del lugar donde es; "" si no es en un lugar
	VenueName   string
	Address     string
	Lat, Lng    float64
	Color       string
	InDays      int    // días desde hoy; negativo = ya pasó
	StartTime   string // hora local de inicio, "HH:MM"
	Minutes     int    // duración
	Photos      []photoSpec
}

const (
	seedCityDane = "05001" // ciudad de los lugares y eventos de ejemplo
	seedTimezone = "America/Bogota"
)

var allWeek = []int{1, 2, 3, 4, 5, 6, 7}

var seedDepartments = []departmentSpec{{
	DaneCode: "05", Name: "Antioquia", Slug: "antioquia", Published: true,
	Summary: "Montañas, café y pueblos de zócalos pintados. Empieza por Medellín y descubre qué hacer, dónde comer y dónde dormir en cada municipio.",
}}

var seedCities = []citySpec{
	{
		DaneCode: "05001", Department: "05", Name: "Medellín", Slug: "medellin", Published: true,
		Summary: "Medellín vive entre montañas, con un clima templado todo el año y un cable que sube a los barrios de ladera. " +
			"Aquí encuentras fondas de comida típica, cafés de la región, hoteles para cada plan y miradores para ver la ciudad de noche.",
		CoverKey: "demo/pl-medellin.svg", Lat: 6.244203, Lng: -75.581211,
	},
	{
		// Sin publicar: /guatape responde 404 (contracts.md N1.6).
		DaneCode: "05321", Department: "05", Name: "Guatapé", Slug: "guatape", Published: false,
		Summary: "Pueblo de zócalos de colores a orillas del embalse.",
		Lat:     6.232500, Lng: -75.158600,
	},
}

var seedPlaces = []placeSpec{
	// Restaurantes.
	{
		Slug: "fonda-la-palma", Name: "Fonda La Palma", Type: "restaurant", Color: "wine",
		Description: "Comida típica en Laureles. Bandeja paisa, sancocho los domingos y jugos de fruta en una casa antigua con patio de helechos. " +
			"Música de cuerda los viernes en la noche.",
		Address: "Carrera 76 # 41-18, Laureles", Lat: 6.245600, Lng: -75.595000,
		Photos: []photoSpec{
			{"demo/pl-fonda-la-palma-1.svg", "Bandeja paisa con arroz, carne, huevo, chorizo y aguacate"},
			{"demo/pl-fonda-la-palma-2.svg", "Jugo de lulo y arepa sobre un mantel amarillo"},
			{"demo/pl-fonda-la-palma-3.svg", "Fachada blanca de la fonda con balcones verdes"},
		},
		Hours: []hoursSpec{{allWeek, "11:30", "21:00"}},
		SpecialDays: []specialDaySpec{
			{InDays: 7, Opens: "12:00", Closes: "17:00", Note: "Horario especial por inventario"},
		},
	},
	{
		Slug: "cafe-el-beneficio", Name: "Café El Beneficio", Type: "restaurant", Color: "yellow",
		Description: "Café de la región en Manila. Métodos filtrados, tinto campesino y repostería de la casa, con granos de fincas del suroeste antioqueño.",
		Address:     "Calle 11 # 43B-25, Manila", Lat: 6.212500, Lng: -75.570500,
		Photos: []photoSpec{
			{"demo/pl-cafe-el-beneficio-1.svg", "Taza de café humeante sobre fondo naranja"},
			{"demo/pl-cafe-el-beneficio-2.svg", "Matas de café con granos rojos entre montañas"},
		},
		Hours: []hoursSpec{{[]int{1, 2, 3, 4, 5, 6}, "07:00", "19:00"}, {[]int{7}, "08:00", "14:00"}},
	},
	{
		Slug: "areperia-la-cosecha", Name: "Arepería La Cosecha", Type: "restaurant", Color: "green",
		Description: "Arepas de maíz pelao asadas en budare, en Buenos Aires. Desayunos con quesito, chocolate caliente y huevos al gusto.",
		Address:     "Calle 49 # 30-12, Buenos Aires", Lat: 6.240000, Lng: -75.556000,
		Photos: []photoSpec{
			{"demo/pl-areperia-la-cosecha-1.svg", "Tres arepas con mantequilla sobre un budare"},
		},
		// Los lunes cierra: ese día no tiene franjas.
		Hours: []hoursSpec{{[]int{2, 3, 4, 5, 6, 7}, "06:30", "14:00"}},
	},
	{
		Slug: "fogon-de-la-70", Name: "Fogón de la 70", Type: "restaurant", Color: "blue",
		Description: "Asados al carbón cerca del estadio. Carnes, chorizos y mazorcas a la parrilla, con terraza y luces de bombillo sobre la calle.",
		Address:     "Carrera 70 # 44-31, Estadio", Lat: 6.253000, Lng: -75.588000,
		Photos: []photoSpec{
			{"demo/pl-fogon-de-la-70-1.svg", "Carnes y chorizos sobre la parrilla con llamas"},
			{"demo/pl-fogon-de-la-70-2.svg", "Calle de noche con fachadas de colores y bombillos"},
		},
		// De jueves a sábado cierra después de medianoche.
		Hours: []hoursSpec{{[]int{2, 3}, "17:00", "23:00"}, {[]int{4, 5, 6}, "17:00", "01:00"}, {[]int{7}, "12:00", "20:00"}},
	},
	// Hoteles.
	{
		Slug: "hotel-los-balcones", Name: "Hotel Los Balcones", Type: "hotel", Color: "sky",
		Description: "Casa de dos pisos en El Poblado, con balcones de flores y habitaciones que dan al jardín. Desayuno incluido y recepción todo el día.",
		Address:     "Carrera 35 # 8A-42, El Poblado", Lat: 6.208800, Lng: -75.567200,
		Photos: []photoSpec{
			{"demo/pl-hotel-los-balcones-1.svg", "Casa blanca de dos pisos con techo rojo y balcón verde"},
			{"demo/pl-hotel-los-balcones-2.svg", "Habitación con cama doble y ventana a las montañas"},
			{"demo/pl-hotel-los-balcones-3.svg", "Balcón con macetas de geranios rojos"},
		},
		Hours: []hoursSpec{{allWeek, "00:00", "23:59"}},
	},
	{
		Slug: "hostal-casa-naranjo", Name: "Hostal Casa Naranjo", Type: "hotel", Color: "yellow",
		Description: "Hostal sencillo en Prado Centro, en una casa republicana con un naranjo en la entrada. Cuartos compartidos y privados, cocina para huéspedes.",
		Address:     "Calle 59 # 50A-14, Prado Centro", Lat: 6.258500, Lng: -75.561500,
		Photos: []photoSpec{
			{"demo/pl-hostal-casa-naranjo-1.svg", "Casa naranja con puerta verde y un árbol de naranjas"},
		},
		Hours: []hoursSpec{{allWeek, "07:00", "22:00"}},
	},
	{
		Slug: "hotel-mirador-del-valle", Name: "Hotel Mirador del Valle", Type: "hotel", Color: "green",
		Description: "Hotel en la ladera de Belén con vista a todo el valle. Terraza con piscina, parqueadero y habitaciones familiares.",
		Address:     "Carrera 84 # 25-60, Belén", Lat: 6.231000, Lng: -75.604000,
		Photos: []photoSpec{
			{"demo/pl-hotel-mirador-del-valle-1.svg", "Edificio blanco del hotel en la ladera con montañas detrás"},
			{"demo/pl-hotel-mirador-del-valle-2.svg", "Terraza con piscina y parasol frente a las montañas"},
		},
		Hours: []hoursSpec{{allWeek, "06:00", "23:00"}},
	},
	// Sitios turísticos.
	{
		Slug: "mirador-las-cometas", Name: "Mirador Las Cometas", Type: "tourist-site", Color: "green",
		Description: "Vista de la ciudad y zona verde para elevar cometas. Senderos cortos, bancas a la sombra y atardeceres sobre el valle.",
		Address:     "Vía al cerro, sector El Volador", Lat: 6.266500, Lng: -75.578000,
		Photos: []photoSpec{
			{"demo/pl-mirador-las-cometas-1.svg", "Cometas sobre el mirador y dos personas mirando"},
			{"demo/pl-mirador-las-cometas-2.svg", "Vista de la ciudad de noche desde el mirador"},
			{"demo/pl-mirador-las-cometas-3.svg", "Sendero entre árboles en la zona verde"},
		},
		Hours: []hoursSpec{{allWeek, "06:00", "18:00"}},
	},
	{
		Slug: "parque-de-los-guaduales", Name: "Parque de los Guaduales", Type: "tourist-site", Color: "wine",
		Description: "Bosque de guaduas con un camino de tierra y miradores de aves. Un plan tranquilo para caminar en familia.",
		Address:     "Carrera 52 # 77-40, Aranjuez", Lat: 6.270000, Lng: -75.565000,
		Photos: []photoSpec{
			{"demo/pl-parque-de-los-guaduales-1.svg", "Guaduas altas a los lados de un camino de tierra"},
		},
		Hours: []hoursSpec{{[]int{2, 3, 4, 5, 6, 7}, "09:00", "17:00"}},
	},
	{
		Slug: "casa-museo-del-tranvia", Name: "Casa Museo del Tranvía", Type: "tourist-site", Color: "blue",
		Description: "Museo pequeño sobre los tranvías y la ciudad de antes, en una casona del centro. Fotos, maquetas y un vagón restaurado.",
		Address:     "Calle 52 # 47-21, Centro", Lat: 6.249000, Lng: -75.568000,
		Photos: []photoSpec{
			{"demo/pl-casa-museo-del-tranvia-1.svg", "Tranvía verde frente a una casona amarilla"},
			{"demo/pl-casa-museo-del-tranvia-2.svg", "Sala del museo con cuadros y una maqueta del tranvía"},
		},
		Hours: []hoursSpec{{[]int{2, 3, 4, 5, 6}, "09:00", "18:00"}, {[]int{7}, "10:00", "16:00"}},
		SpecialDays: []specialDaySpec{
			{InDays: 3, Closed: true, Note: "Cerrado por mantenimiento"},
		},
	},
}

var seedEvents = []eventSpec{
	{
		Slug: "festival-de-cometas", Title: "Festival de cometas", Color: "blue",
		Description: "Trae tu cometa o arma una en el taller. Habrá concurso de la cometa más grande y música en vivo al atardecer.",
		HostName:    "Mirador Las Cometas", Place: "mirador-las-cometas",
		VenueName: "Mirador Las Cometas", Address: "Vía al cerro, sector El Volador", Lat: 6.266500, Lng: -75.578000,
		InDays: 5, StartTime: "16:00", Minutes: 240,
		Photos: []photoSpec{{"demo/pl-festival-de-cometas-1.svg", "Sol y cometas sobre un cielo azul"}},
	},
	{
		Slug: "noche-de-trova", Title: "Noche de trova paisa", Color: "wine",
		Description: "Trovadores de la región se enfrentan en duelos de versos. Entrada libre; la cocina abre hasta tarde.",
		HostName:    "Fonda La Palma", Place: "fonda-la-palma",
		VenueName: "Fonda La Palma", Address: "Carrera 76 # 41-18, Laureles", Lat: 6.245600, Lng: -75.595000,
		InDays: 12, StartTime: "19:00", Minutes: 240,
		Photos: []photoSpec{{"demo/pl-noche-de-trova-1.svg", "Guitarra bajo la luna en una noche roja"}},
	},
	{
		Slug: "mercado-de-cafe", Title: "Mercado de café de origen", Color: "yellow",
		Description: "Productores del suroeste venden café en grano y molido. Catas guiadas cada hora y charlas sobre el beneficio del grano.",
		HostName:    "Colectivo de caficultores", Place: "",
		VenueName: "Parque de Manila", Address: "Calle 11 con Carrera 43C, Manila", Lat: 6.211800, Lng: -75.571200,
		InDays: 20, StartTime: "09:00", Minutes: 360,
		Photos: []photoSpec{{"demo/pl-mercado-de-cafe-1.svg", "Puestos de mercado con toldos y sacos de café"}},
	},
	{
		// Ya terminó: no se lista, pero su página responde con ended: true.
		Slug: "caminata-al-amanecer", Title: "Caminata al amanecer", Color: "green",
		Description: "Recorrido guiado por el bosque de guaduas para ver el amanecer y las aves de la mañana.",
		HostName:    "Parque de los Guaduales", Place: "parque-de-los-guaduales",
		VenueName: "Parque de los Guaduales", Address: "Carrera 52 # 77-40, Aranjuez", Lat: 6.270000, Lng: -75.565000,
		InDays: -10, StartTime: "05:30", Minutes: 180,
		Photos: []photoSpec{{"demo/pl-caminata-al-amanecer-1.svg", "Dos personas caminan hacia el sol que sale entre montañas"}},
	},
}

// personSpec es una persona de prueba (users.is_dev): se elige sin contraseña
// en desarrollo (X-Dev-Person / cookie dev_person) y la API la rechaza fuera
// de desarrollo. password_hash no es un hash válido: nunca puede iniciar
// sesión cuando llegue el login (N5).
type personSpec struct {
	Email string // @example.invalid: nunca es un correo real
	Name  string
	Admin bool // users.is_platform_admin
}

// seedPersons son las personas de prueba de N2 (contracts.md N2.2).
var seedPersons = []personSpec{
	{Email: "laura.prueba@example.invalid", Name: "Laura (prueba)"},
	{Email: "andres.prueba@example.invalid", Name: "Andrés (prueba)"},
	{Email: "sofia.prueba@example.invalid", Name: "Sofía (prueba)"},
	{Email: "admin.prueba@example.invalid", Name: "Admin (prueba)", Admin: true},
}

// seedOwnerEmail es la dueña de los lugares y eventos de ejemplo.
const seedOwnerEmail = "laura.prueba@example.invalid"

// devPasswordHash marca a las personas de prueba: no es un hash argon2id, así
// que ninguna contraseña coincide.
const devPasswordHash = "!dev-no-login" // #nosec G101 -- marca fija, no es una contraseña
