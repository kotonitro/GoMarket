package inventario

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizarEncabezadoYAlias(t *testing.T) {
	casos := map[string]string{
		"Código de Barras *": "codigo_de_barras",
		"Precio (CLP)":       "precio_clp",
		"Stock Mínimo":       "stock_minimo",
		"  EAN-13  ":         "ean_13",
		"Unidad de medida":   "unidad_de_medida",
		"":                   "",
	}
	for entrada, esperado := range casos {
		assert.Equal(t, esperado, normalizarEncabezado(entrada), "entrada %q", entrada)
	}

	esperados := map[string]struct {
		campo     string
		prioridad int
	}{
		"codigo_barras":     {colCodigoBarras, 0},
		"codigo_de_barras":  {colCodigoBarras, 1},
		"ean13":             {colCodigoBarras, 1},
		"codigo":            {colCodigoBarras, 2},
		"sku":               {colCodigoBarras, 2},
		"nombre_producto":   {colNombre, 1},
		"producto":          {colNombre, 1},
		"descripcion_corta": {colNombre, 2},
		"detalle":           {colDescripcion, 1},
		"categoria":         {colCategoria, 0},
		"rubro":             {colCategoria, 1},
		"marca":             {colMarca, 0},
		"precio_clp":        {colPrecio, 1},
		"precio_venta":      {colPrecio, 1},
		"valor":             {colPrecio, 2},
		"stock_actual":      {colStock, 1},
		"existencia":        {colStock, 1},
		"stock_minimo":      {colStockMinimo, 0},
		"min_stock":         {colStockMinimo, 1},
		"unidad_medida":     {colUnidad, 1},
		"estado":            {colEstado, 0},
		"activo":            {colEstado, 1},
	}
	for encabezado, esperado := range esperados {
		resuelto, ok := aliasPorEncabezado[normalizarEncabezado(encabezado)]
		require.True(t, ok, "encabezado %q debería tener alias", encabezado)
		assert.Equal(t, esperado.campo, resuelto.campo, "encabezado %q", encabezado)
		assert.Equal(t, esperado.prioridad, resuelto.prioridad, "encabezado %q", encabezado)
	}
}

func TestParsearNumeroDecimal(t *testing.T) {
	validos := []struct {
		entrada  string
		esperado float64
	}{
		{"1990", 1990},
		{"1.990", 1990},
		{"1,990", 1990},
		{"1.990,50", 1990.5},
		{"1,990.50", 1990.5},
		{"1990,5", 1990.5},
		{"12,50", 12.5},
		{"1234.56", 1234.56},
		{"0.5", 0.5},
		{"0,500", 0.5},
		{"$ 12.345", 12345},
		{"$1.990", 1990},
		{"12.500 CLP", 12500},
		{"1990 clp", 1990},
		{"1,000,000", 1000000},
		{"1.234.567", 1234567},
		{"+1500", 1500},
		{"-2.500", -2500},
		{"1 990", 1990},
		{"1\u00a0990,50", 1990.5},
		{"12,5", 12.5},
		{"1.5", 1.5},
	}
	for _, caso := range validos {
		t.Run("valido_"+caso.entrada, func(t *testing.T) {
			numero, err := parsearNumeroDecimal(caso.entrada)
			require.NoError(t, err)
			assert.InDelta(t, caso.esperado, numero, 0.000001)
		})
	}

	invalidos := []string{"", "   ", "$", "abc", "12abc", "1.2.3", "1,2,3", "1..2", "12.34.567", "1e3", "NaN", "--5", "1,", ",5", "1,234.56.78"}
	for _, entrada := range invalidos {
		t.Run("invalido_"+entrada, func(t *testing.T) {
			_, err := parsearNumeroDecimal(entrada)
			assert.Error(t, err, "entrada %q", entrada)
		})
	}
}

func TestNormalizarCodigoBarras(t *testing.T) {
	codigo, rellenado, err := normalizarCodigoBarras("7801234567890")
	require.NoError(t, err)
	assert.Equal(t, "7801234567890", codigo)
	assert.False(t, rellenado)

	codigo, rellenado, err = normalizarCodigoBarras("123456789012")
	require.NoError(t, err)
	assert.Equal(t, "0123456789012", codigo)
	assert.True(t, rellenado)

	codigo, rellenado, err = normalizarCodigoBarras("'7801234567890")
	require.NoError(t, err)
	assert.Equal(t, "7801234567890", codigo)
	assert.False(t, rellenado)

	codigo, rellenado, err = normalizarCodigoBarras(" 7801234567890.0 ")
	require.NoError(t, err)
	assert.Equal(t, "7801234567890", codigo)
	assert.False(t, rellenado)

	codigo, _, err = normalizarCodigoBarras("780 1234 567890")
	require.NoError(t, err)
	assert.Equal(t, "7801234567890", codigo)

	_, _, err = normalizarCodigoBarras("")
	assert.ErrorContains(t, err, "obligatorio")

	_, _, err = normalizarCodigoBarras("ABC-001")
	assert.ErrorContains(t, err, "solo dígitos")

	_, _, err = normalizarCodigoBarras("12345")
	assert.ErrorContains(t, err, "13 dígitos")

	_, _, err = normalizarCodigoBarras("7,80123E+12")
	assert.ErrorContains(t, err, "notación científica")
}

func TestParsearEstado(t *testing.T) {
	for _, valor := range []string{"Activo", "activa", "1", "Sí", "true", "habilitado", "vigente"} {
		estado, err := parsearEstado(valor)
		require.NoError(t, err, "valor %q", valor)
		assert.True(t, estado, "valor %q", valor)
	}
	for _, valor := range []string{"Inactivo", "0", "no", "false", "descontinuado", "baja"} {
		estado, err := parsearEstado(valor)
		require.NoError(t, err, "valor %q", valor)
		assert.False(t, estado, "valor %q", valor)
	}
	_, err := parsearEstado("quizás")
	assert.ErrorContains(t, err, "Estado inválido")
}

func codificarUTF16(texto string, orden binary.ByteOrder, bom []byte) []byte {
	unidades := utf16.Encode([]rune(texto))
	datos := make([]byte, 0, len(bom)+len(unidades)*2)
	datos = append(datos, bom...)
	for _, unidad := range unidades {
		var par [2]byte
		orden.PutUint16(par[:], unidad)
		datos = append(datos, par[:]...)
	}
	return datos
}

func TestDecodificarContenido(t *testing.T) {
	conBom := append([]byte{0xEF, 0xBB, 0xBF}, []byte("Código;Nombre")...)
	assert.Equal(t, "Código;Nombre", decodificarContenido(conBom))

	// Windows-1252: í = 0xED, ó = 0xF3
	cp1252 := []byte("C\xf3digo;Art\xedculos;Descripci\xf3n")
	assert.Equal(t, "Código;Artículos;Descripción", decodificarContenido(cp1252))

	texto := "Código\tNombre\r\n7801234567890\tTé Verde\r\n"
	utf16le := codificarUTF16(texto, binary.LittleEndian, []byte{0xFF, 0xFE})
	assert.Equal(t, texto, decodificarContenido(utf16le))

	utf16be := codificarUTF16(texto, binary.BigEndian, []byte{0xFE, 0xFF})
	assert.Equal(t, texto, decodificarContenido(utf16be))
}

func TestDetectarSeparadorYLineaSep(t *testing.T) {
	assert.Equal(t, ',', detectarSeparador("codigo_barras,nombre,precio\n1,2,3"))
	assert.Equal(t, ';', detectarSeparador("codigo_barras;nombre;precio\n1;2;3"))
	assert.Equal(t, '\t', detectarSeparador("codigo_barras\tnombre\tprecio\n1\t2\t3"))
	assert.Equal(t, ',', detectarSeparador(`"Código;Barras",nombre,precio`))
	assert.Equal(t, ',', detectarSeparador("solo_una_columna\nvalor"))

	sep, resto, ok := detectarLineaSep("sep=;\r\nA;B\r\n")
	assert.True(t, ok)
	assert.Equal(t, ';', sep)
	assert.Equal(t, "A;B\r\n", resto)

	_, _, ok = detectarLineaSep("codigo_barras;nombre;precio\r\n")
	assert.False(t, ok)
}

func TestParsearCSVInventario_Completo(t *testing.T) {
	contenido := "\xEF\xBB\xBF" +
		"Código de Barras;Producto;Detalle;Categoría;Marca;Precio (CLP);Stock Actual;Stock Mínimo;Unidad;Activo;Columna Rara\r\n" +
		"7800000000001;Arroz Grado 1;Bolsa 1 kg;Abarrotes;Marca Uno;1.990;25;5;unidades;Sí;ignorar\r\n" +
		"123456789012;Leche Entera;;Lácteos;;$ 1.250,50;10;;litros;Inactivo;\r\n" +
		"7800000000003;Producto Malo;;;;abc;5;2;;;\r\n"

	archivo, err := ParsearCSVInventario([]byte(contenido))
	require.NoError(t, err)
	require.Len(t, archivo.Filas, 3)

	assert.Equal(t, "Código de Barras", archivo.Columnas.Detectadas[colCodigoBarras])
	assert.Equal(t, "Producto", archivo.Columnas.Detectadas[colNombre])
	assert.Equal(t, "Detalle", archivo.Columnas.Detectadas[colDescripcion])
	assert.Equal(t, "Categoría", archivo.Columnas.Detectadas[colCategoria])
	assert.Equal(t, "Marca", archivo.Columnas.Detectadas[colMarca])
	assert.Equal(t, "Precio (CLP)", archivo.Columnas.Detectadas[colPrecio])
	assert.Equal(t, "Stock Actual", archivo.Columnas.Detectadas[colStock])
	assert.Equal(t, "Stock Mínimo", archivo.Columnas.Detectadas[colStockMinimo])
	assert.Equal(t, "Unidad", archivo.Columnas.Detectadas[colUnidad])
	assert.Equal(t, "Activo", archivo.Columnas.Detectadas[colEstado])
	assert.Contains(t, archivo.Columnas.Ignoradas, "Columna Rara")

	primera := archivo.Filas[0]
	assert.Equal(t, 2, primera.Fila)
	assert.Empty(t, primera.Errores)
	assert.Equal(t, "7800000000001", primera.CodigoBarras)
	assert.Equal(t, "Arroz Grado 1", primera.Nombre)
	assert.Equal(t, "Bolsa 1 kg", primera.Descripcion)
	assert.Equal(t, "Abarrotes", primera.Categoria)
	assert.Equal(t, "Marca Uno", primera.Marca)
	assert.Equal(t, 1990.0, primera.Precio)
	assert.True(t, primera.StockPresente)
	assert.Equal(t, 25, primera.Stock)
	assert.True(t, primera.StockMinimoPresente)
	assert.Equal(t, 5, primera.StockMinimo)
	assert.Equal(t, "unidades", primera.Unidad)
	require.NotNil(t, primera.Estado)
	assert.True(t, *primera.Estado)

	segunda := archivo.Filas[1]
	assert.Equal(t, 3, segunda.Fila)
	assert.Empty(t, segunda.Errores)
	assert.Equal(t, "0123456789012", segunda.CodigoBarras)
	assert.NotEmpty(t, segunda.Avisos)
	assert.Equal(t, "Leche Entera", segunda.Nombre)
	assert.Equal(t, "", segunda.Descripcion)
	assert.Equal(t, "Lácteos", segunda.Categoria)
	assert.Equal(t, 1250.5, segunda.Precio)
	assert.True(t, segunda.StockPresente)
	assert.Equal(t, 10, segunda.Stock)
	assert.False(t, segunda.StockMinimoPresente)
	assert.Equal(t, "litros", segunda.Unidad)
	require.NotNil(t, segunda.Estado)
	assert.False(t, *segunda.Estado)

	tercera := archivo.Filas[2]
	assert.Equal(t, 4, tercera.Fila)
	assert.Equal(t, "7800000000003", tercera.CodigoBarras)
	assert.Equal(t, "Producto Malo", tercera.Nombre)
	require.NotEmpty(t, tercera.Errores)
	assert.Contains(t, strings.Join(tercera.Errores, " "), "precio")
}

func TestParsearCSVInventario_PrioridadDeColumnas(t *testing.T) {
	contenido := "codigo;codigo_barras;nombre;precio\nABC-001;7801234567890;Producto OK;1000\n"
	archivo, err := ParsearCSVInventario([]byte(contenido))
	require.NoError(t, err)
	require.Len(t, archivo.Filas, 1)
	assert.Empty(t, archivo.Filas[0].Errores)
	assert.Equal(t, "7801234567890", archivo.Filas[0].CodigoBarras)
	assert.Equal(t, "codigo_barras", archivo.Columnas.Detectadas[colCodigoBarras])
	assert.Contains(t, archivo.Columnas.Ignoradas, "codigo")

	duplicado := "codigo_barras;nombre;nombre;precio\n7801234567890;Uno;Dos;1000\n"
	_, err = ParsearCSVInventario([]byte(duplicado))
	assert.ErrorContains(t, err, "más de una columna para nombre")
}

func TestParsearCSVInventario_ErroresDeArchivo(t *testing.T) {
	_, err := ParsearCSVInventario([]byte("   "))
	assert.ErrorContains(t, err, "vacío")

	_, err = ParsearCSVInventario([]byte("PK\x03\x04contenido binario"))
	assert.ErrorContains(t, err, "Excel (.xlsx)")

	_, err = ParsearCSVInventario([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
	assert.ErrorContains(t, err, "Excel antiguo (.xls)")

	_, err = ParsearCSVInventario([]byte("codigo_barras;nombre;precio\r\n"))
	assert.ErrorContains(t, err, "no contiene productos")

	_, err = ParsearCSVInventario([]byte("nombre;precio\r\nProducto;1000\r\n"))
	assert.ErrorContains(t, err, "Faltan columnas obligatorias")
	assert.ErrorContains(t, err, "código de barras")

	var filas strings.Builder
	filas.WriteString("codigo_barras,nombre,precio\n")
	for i := 0; i < maxImportFilas+1; i++ {
		fmt.Fprintf(&filas, "7801234%05d,Producto %d,1000\n", i, i)
	}
	_, err = ParsearCSVInventario([]byte(filas.String()))
	assert.ErrorContains(t, err, "supera el máximo de 5000 filas")
}

func TestParsearCSVInventario_LineaSepYMultilinea(t *testing.T) {
	conSep := "sep=;\r\ncodigo_barras;nombre;precio\r\n7801234567890;Producto;1000\r\n"
	archivo, err := ParsearCSVInventario([]byte(conSep))
	require.NoError(t, err)
	require.Len(t, archivo.Filas, 1)
	assert.Equal(t, 3, archivo.Filas[0].Fila)

	multilinea := "codigo_barras,nombre,descripcion,precio,stock\n" +
		"7800000000009,\"Producto \"\"Especial\"\"\",\"Línea 1\nLínea 2\",1500,3\n" +
		"7800000000010,Siguiente,,2000,4\n"
	archivo, err = ParsearCSVInventario([]byte(multilinea))
	require.NoError(t, err)
	require.Len(t, archivo.Filas, 2)
	assert.Equal(t, `Producto "Especial"`, archivo.Filas[0].Nombre)
	assert.Equal(t, "Línea 1\nLínea 2", archivo.Filas[0].Descripcion)
	assert.Equal(t, 4, archivo.Filas[1].Fila)
	assert.Equal(t, "Siguiente", archivo.Filas[1].Nombre)
}

func TestParsearCSVInventario_OpcionalesYValidaciones(t *testing.T) {
	minima := "codigo_barras;nombre;precio\n7801234567890;Solo mínimo;1000\n"
	archivo, err := ParsearCSVInventario([]byte(minima))
	require.NoError(t, err)
	fila := archivo.Filas[0]
	assert.Empty(t, fila.Errores)
	assert.False(t, fila.StockPresente)
	assert.False(t, fila.StockMinimoPresente)
	assert.Nil(t, fila.Estado)

	extensa := "codigo_barras;nombre;descripcion;categoria;marca;precio;stock;stock_minimo;unidad;estado\n" +
		"7801234567890;" + strings.Repeat("A", maxLargoNombre+1) + ";" + strings.Repeat("D", maxLargoDescripcion+1) + ";" + strings.Repeat("C", maxLargoCategoria+1) + ";" + strings.Repeat("M", maxLargoMarca+1) + ";1000;5.5;abc;" + strings.Repeat("U", maxLargoUnidad+1) + ";quizás\n"
	archivo, err = ParsearCSVInventario([]byte(extensa))
	require.NoError(t, err)
	fila = archivo.Filas[0]
	mensajes := strings.Join(fila.Errores, " | ")
	assert.Contains(t, mensajes, "nombre no puede superar")
	assert.Contains(t, mensajes, "descripción")
	assert.Contains(t, mensajes, "categoría no puede superar")
	assert.Contains(t, mensajes, "marca no puede superar")
	assert.Contains(t, mensajes, "stock debe ser un número entero")
	assert.Contains(t, mensajes, "stock mínimo")
	assert.Contains(t, mensajes, "unidad no puede superar")
	assert.Contains(t, mensajes, "Estado inválido")

	negativos := "codigo_barras;nombre;precio;stock;stock_minimo\n7801234567890;Negativo;0;-3;-1\n"
	archivo, err = ParsearCSVInventario([]byte(negativos))
	require.NoError(t, err)
	mensajes = strings.Join(archivo.Filas[0].Errores, " | ")
	assert.Contains(t, mensajes, "precio debe ser mayor a cero")
	assert.Contains(t, mensajes, "stock debe ser un número entero")
	assert.Contains(t, mensajes, "stock mínimo debe ser un número entero")
}

func TestParsearCSVInventario_UTF16YWindows1252(t *testing.T) {
	textoUTF16 := "Código de Barras\tNombre\tPrecio\r\n7801234567890\tTé Verde\t1.500\r\n"
	datos := codificarUTF16(textoUTF16, binary.LittleEndian, []byte{0xFF, 0xFE})
	archivo, err := ParsearCSVInventario(datos)
	require.NoError(t, err)
	require.Len(t, archivo.Filas, 1)
	assert.Equal(t, "Té Verde", archivo.Filas[0].Nombre)
	assert.Equal(t, 1500.0, archivo.Filas[0].Precio)

	cp1252 := []byte("C\xf3digo;Nombre;Precio\r\n7801234567890;Art\xedculos de escritorio;1000\r\n")
	archivo, err = ParsearCSVInventario(cp1252)
	require.NoError(t, err)
	require.Len(t, archivo.Filas, 1)
	assert.Equal(t, "Artículos de escritorio", archivo.Filas[0].Nombre)
}

func TestEscribirCSVExportacion_FormatosYRoundTrip(t *testing.T) {
	productos := []Producto{
		{
			CodigoBarras: "7800000000001",
			Nombre:       `Café con "leche"`,
			Descripcion:  "Nota; con punto y coma\nsegunda línea",
			Precio:       1990.5,
			Stock:        12,
			StockMinimo:  3,
			Marca:        "Marca;X",
			Unidad:       "unidades",
			Estado:       true,
			Categoria:    Categoria{NombreCategoria: "Bebidas"},
		},
		{
			CodigoBarras: "7800000000002",
			Nombre:       "Té",
			Precio:       1000,
			Stock:        0,
			StockMinimo:  5,
			Marca:        "",
			Unidad:       "kg",
			Estado:       false,
			Categoria:    Categoria{NombreCategoria: "Infusiones"},
		},
	}

	excel, err := EscribirCSVExportacion(productos, FormatoExportacionExcel)
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(excel, []byte{0xEF, 0xBB, 0xBF}), "Excel debe llevar BOM UTF-8")
	textoExcel := string(excel)
	assert.Contains(t, textoExcel, "codigo_barras;nombre;descripcion;categoria;marca;precio;stock;stock_minimo;unidad;estado\r\n")
	assert.Contains(t, textoExcel, "1990,5")
	assert.Contains(t, textoExcel, ";Activo\r\n")
	assert.Contains(t, textoExcel, ";Inactivo\r\n")

	excelLeido, err := ParsearCSVInventario(excel)
	require.NoError(t, err)
	require.Len(t, excelLeido.Filas, 2)
	primera := excelLeido.Filas[0]
	assert.Empty(t, primera.Errores)
	assert.Equal(t, "7800000000001", primera.CodigoBarras)
	assert.Equal(t, `Café con "leche"`, primera.Nombre)
	assert.Equal(t, "Nota; con punto y coma\nsegunda línea", primera.Descripcion)
	assert.Equal(t, "Bebidas", primera.Categoria)
	assert.Equal(t, "Marca;X", primera.Marca)
	assert.Equal(t, 1990.5, primera.Precio)
	assert.Equal(t, 12, primera.Stock)
	assert.Equal(t, 3, primera.StockMinimo)
	assert.Equal(t, "unidades", primera.Unidad)
	require.NotNil(t, primera.Estado)
	assert.True(t, *primera.Estado)

	segunda := excelLeido.Filas[1]
	assert.Empty(t, segunda.Errores)
	assert.Equal(t, "Té", segunda.Nombre)
	assert.Equal(t, "Infusiones", segunda.Categoria)
	assert.Equal(t, 1000.0, segunda.Precio)
	assert.Equal(t, 0, segunda.Stock)
	require.NotNil(t, segunda.Estado)
	assert.False(t, *segunda.Estado)

	estandar, err := EscribirCSVExportacion(productos, FormatoExportacionEstandar)
	require.NoError(t, err)
	assert.False(t, bytes.HasPrefix(estandar, []byte{0xEF, 0xBB, 0xBF}), "el formato estándar no debe llevar BOM")
	textoEstandar := string(estandar)
	assert.True(t, strings.HasPrefix(textoEstandar, "codigo_barras,nombre,descripcion,categoria,marca,precio,stock,stock_minimo,unidad,estado\r\n"))
	assert.Contains(t, textoEstandar, "1990.5")
	assert.Contains(t, textoEstandar, ",Activo\r\n")

	estandarLeido, err := ParsearCSVInventario(estandar)
	require.NoError(t, err)
	require.Len(t, estandarLeido.Filas, 2)
	assert.Empty(t, estandarLeido.Filas[0].Errores)
	assert.Equal(t, 1990.5, estandarLeido.Filas[0].Precio)
	assert.Equal(t, "Nota; con punto y coma\nsegunda línea", estandarLeido.Filas[0].Descripcion)

	plantilla, err := EscribirPlantillaCSV()
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(plantilla, []byte{0xEF, 0xBB, 0xBF}))
	assert.Equal(t, "codigo_barras;nombre;descripcion;categoria;marca;precio;stock;stock_minimo;unidad;estado\r\n", string(plantilla[3:]))

	_, err = EscribirCSVExportacion(productos, FormatoExportacion("xml"))
	assert.Error(t, err)
}
