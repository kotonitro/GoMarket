package inventario

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	maxImportBytes = 5 << 20
	maxImportFilas = 5000
	maxStock       = 1_000_000_000
	maxPrecio      = 1_000_000_000_000

	maxLargoNombre      = 200
	maxLargoDescripcion = 1000
	maxLargoMarca       = 100
	maxLargoCategoria   = 100
	maxLargoUnidad      = 30
)

// Columnas canónicas del CSV de inventario.
const (
	colCodigoBarras = "codigo_barras"
	colNombre       = "nombre"
	colDescripcion  = "descripcion"
	colCategoria    = "categoria"
	colMarca        = "marca"
	colPrecio       = "precio"
	colStock        = "stock"
	colStockMinimo  = "stock_minimo"
	colUnidad       = "unidad"
	colEstado       = "estado"
)

// FormatoExportacion selecciona el dialecto CSV de salida.
type FormatoExportacion string

const (
	// FormatoExportacionExcel usa «;» como separador, coma decimal y BOM UTF-8,
	// pensado para abrirse directamente en Excel u hojas de cálculo en español.
	FormatoExportacionExcel FormatoExportacion = "excel"
	// FormatoExportacionEstandar usa «,» como separador y punto decimal.
	FormatoExportacionEstandar FormatoExportacion = "estandar"
)

var columnasExportacion = []string{
	colCodigoBarras,
	colNombre,
	colDescripcion,
	colCategoria,
	colMarca,
	colPrecio,
	colStock,
	colStockMinimo,
	colUnidad,
	colEstado,
}

var columnasObligatoriasImportacion = []string{colCodigoBarras, colNombre, colPrecio}

var etiquetasColumna = map[string]string{
	colCodigoBarras: "código de barras",
	colNombre:       "nombre",
	colPrecio:       "precio",
}

type reglaAlias struct {
	Campo     string
	Principal []string
	Respaldo  []string
}

// Las claves de Principal y Respaldo deben estar normalizadas (minúsculas, sin
// tildes y con «_» en lugar de espacios o signos).
var reglasAlias = []reglaAlias{
	{
		Campo: colCodigoBarras,
		Principal: []string{
			"codigo_de_barras", "codigo_barra", "cod_barra", "codbarra", "barcode", "bar_code",
			"ean", "ean13", "ean_13", "upc", "upca", "upc_a", "codigo_ean", "codigo_ean13",
			"codigo_barras_ean",
		},
		Respaldo: []string{"codigo", "sku", "codigo_producto", "clave", "cod"},
	},
	{
		Campo: colNombre,
		Principal: []string{
			"nombre_producto", "nombre_del_producto", "producto", "articulo", "item", "name",
			"product", "product_name", "titulo", "glosa",
		},
		Respaldo: []string{"descripcion_corta"},
	},
	{
		Campo: colDescripcion,
		Principal: []string{
			"detalle", "description", "descripcion_producto", "descripcion_larga",
			"observaciones", "observacion",
		},
	},
	{
		Campo:     colCategoria,
		Principal: []string{"category", "rubro", "familia", "grupo", "clasificacion", "categoria_producto"},
		Respaldo:  []string{"tipo", "seccion"},
	},
	{
		Campo:     colMarca,
		Principal: []string{"brand", "fabricante"},
	},
	{
		Campo: colPrecio,
		Principal: []string{
			"precio_venta", "precio_unitario", "precio_publico", "precio_normal", "precio_lista",
			"precio_clp", "pvp", "price", "valor_venta", "venta", "precio_de_venta",
		},
		Respaldo: []string{"valor", "monto", "importe"},
	},
	{
		Campo: colStock,
		Principal: []string{
			"stock_actual", "cantidad", "cantidad_actual", "existencias", "existencia", "inventario",
			"stock_disponible", "saldo", "qty", "quantity", "unidades", "unidades_disponibles",
			"stock_fisico", "cantidad_en_stock",
		},
		Respaldo: []string{"cant"},
	},
	{
		Campo: colStockMinimo,
		Principal: []string{
			"minimo", "stock_min", "min_stock", "stock_critico", "stock_alerta", "alerta_stock",
			"stock_minimo_alerta", "punto_de_reorden", "reorden", "minimo_stock",
		},
		Respaldo: []string{"min"},
	},
	{
		Campo:     colUnidad,
		Principal: []string{"unidad_medida", "unidad_de_medida", "um", "unit", "unidad_venta", "unidad_comercial", "medida"},
	},
	{
		Campo:     colEstado,
		Principal: []string{"status", "activo", "habilitado", "vigente", "activa", "estado_producto"},
	},
}

type aliasResuelto struct {
	campo     string
	prioridad int
}

var aliasPorEncabezado = construirAliasPorEncabezado()

func construirAliasPorEncabezado() map[string]aliasResuelto {
	res := make(map[string]aliasResuelto)
	for _, columna := range columnasExportacion {
		res[normalizarEncabezado(columna)] = aliasResuelto{campo: columna, prioridad: 0}
	}
	for _, regla := range reglasAlias {
		for _, alias := range regla.Principal {
			res[normalizarEncabezado(alias)] = aliasResuelto{campo: regla.Campo, prioridad: 1}
		}
		for _, alias := range regla.Respaldo {
			res[normalizarEncabezado(alias)] = aliasResuelto{campo: regla.Campo, prioridad: 2}
		}
	}
	return res
}

func quitarAcento(r rune) rune {
	switch r {
	case 'á', 'à', 'ä', 'â', 'ã':
		return 'a'
	case 'é', 'è', 'ë', 'ê':
		return 'e'
	case 'í', 'ì', 'ï', 'î':
		return 'i'
	case 'ó', 'ò', 'ö', 'ô', 'õ':
		return 'o'
	case 'ú', 'ù', 'ü', 'û':
		return 'u'
	case 'ñ':
		return 'n'
	case 'ç':
		return 'c'
	}
	return r
}

func normalizarEncabezado(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	ultimoGuionBajo := false
	for _, r := range s {
		r = quitarAcento(r)
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			ultimoGuionBajo = false
			continue
		}
		if !ultimoGuionBajo && b.Len() > 0 {
			b.WriteByte('_')
			ultimoGuionBajo = true
		}
	}
	return strings.Trim(b.String(), "_")
}

func etiquetaColumna(campo string) string {
	if etiqueta, ok := etiquetasColumna[campo]; ok {
		return etiqueta
	}
	return campo
}

// ColumnasImportacion describe cómo se interpretaron los encabezados del CSV.
type ColumnasImportacion struct {
	Detectadas map[string]string `json:"detectadas"`
	Ignoradas  []string          `json:"ignoradas"`
}

// ProductoImportado es una fila del CSV ya normalizada. Los errores de esa
// fila se acumulan en Errores para que la vista previa los muestre todos juntos.
type ProductoImportado struct {
	Fila                int
	CodigoBarras        string
	Nombre              string
	Descripcion         string
	Categoria           string
	Marca               string
	Precio              float64
	Stock               int
	StockPresente       bool
	StockMinimo         int
	StockMinimoPresente bool
	Unidad              string
	Estado              *bool
	Errores             []string
	Avisos              []string
}

// ArchivoImportado es el resultado de interpretar un CSV de inventario.
type ArchivoImportado struct {
	Columnas ColumnasImportacion
	Filas    []ProductoImportado
}

type opcionesFormatoCSV struct {
	separador rune
	decimal   rune
	bom       bool
}

func opcionesFormatoCSVDe(formato FormatoExportacion) (opcionesFormatoCSV, bool) {
	switch formato {
	case "", FormatoExportacionExcel:
		return opcionesFormatoCSV{separador: ';', decimal: ',', bom: true}, true
	case FormatoExportacionEstandar:
		return opcionesFormatoCSV{separador: ',', decimal: '.', bom: false}, true
	default:
		return opcionesFormatoCSV{}, false
	}
}

func escribirCSV(encabezados []string, registros [][]string, opciones opcionesFormatoCSV) ([]byte, error) {
	var buf bytes.Buffer
	if opciones.bom {
		buf.Write([]byte{0xEF, 0xBB, 0xBF})
	}
	writer := csv.NewWriter(&buf)
	writer.Comma = opciones.separador
	writer.UseCRLF = true
	if err := writer.Write(encabezados); err != nil {
		return nil, err
	}
	for _, registro := range registros {
		if err := writer.Write(registro); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func formatearNumeroCSV(valor float64, decimal rune) string {
	s := strconv.FormatFloat(valor, 'f', -1, 64)
	if decimal == ',' {
		s = strings.ReplaceAll(s, ".", ",")
	}
	return s
}

// EscribirCSVExportacion serializa el catálogo completo (activos e inactivos)
// con las columnas canónicas que el importador puede volver a leer.
func EscribirCSVExportacion(productos []Producto, formato FormatoExportacion) ([]byte, error) {
	opciones, ok := opcionesFormatoCSVDe(formato)
	if !ok {
		return nil, fmt.Errorf("formato de exportación desconocido: %q", formato)
	}
	registros := make([][]string, 0, len(productos))
	for _, p := range productos {
		categoria := strings.TrimSpace(p.Categoria.NombreCategoria)
		if categoria == "" {
			categoria = "Sin categoría"
		}
		unidad := strings.TrimSpace(p.Unidad)
		if unidad == "" {
			unidad = "unidades"
		}
		estado := "Inactivo"
		if p.Estado {
			estado = "Activo"
		}
		registros = append(registros, []string{
			p.CodigoBarras,
			p.Nombre,
			p.Descripcion,
			categoria,
			p.Marca,
			formatearNumeroCSV(p.Precio, opciones.decimal),
			strconv.Itoa(p.Stock),
			strconv.Itoa(p.StockMinimo),
			unidad,
			estado,
		})
	}
	return escribirCSV(columnasExportacion, registros, opciones)
}

// EscribirPlantillaCSV devuelve solo los encabezados canónicos en formato Excel.
func EscribirPlantillaCSV() ([]byte, error) {
	opciones, _ := opcionesFormatoCSVDe(FormatoExportacionExcel)
	return escribirCSV(columnasExportacion, nil, opciones)
}

func decodificarUTF16(datos []byte, orden binary.ByteOrder) string {
	n := len(datos) / 2
	unidades := make([]uint16, n)
	for i := 0; i < n; i++ {
		unidades[i] = orden.Uint16(datos[2*i:])
	}
	return string(utf16.Decode(unidades))
}

var cp1252Especiales = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

func decodificarWindows1252(datos []byte) string {
	var b strings.Builder
	b.Grow(len(datos))
	for _, c := range datos {
		switch {
		case c < 0x80:
			b.WriteByte(c)
		case c < 0xA0:
			b.WriteRune(cp1252Especiales[c-0x80])
		default:
			b.WriteRune(rune(c))
		}
	}
	return b.String()
}

// decodificarContenido acepta UTF-8 (con o sin BOM), UTF-16 con BOM (habitual en
// exportaciones «Texto Unicode» de Excel) y cae a Windows-1252 si el archivo no
// es UTF-8 válido (exportaciones antiguas de Excel en español).
func decodificarContenido(datos []byte) string {
	if bytes.HasPrefix(datos, []byte{0xEF, 0xBB, 0xBF}) {
		datos = datos[3:]
	}
	if len(datos) >= 2 {
		if datos[0] == 0xFF && datos[1] == 0xFE {
			return decodificarUTF16(datos[2:], binary.LittleEndian)
		}
		if datos[0] == 0xFE && datos[1] == 0xFF {
			return decodificarUTF16(datos[2:], binary.BigEndian)
		}
	}
	if utf8.Valid(datos) {
		return string(datos)
	}
	return decodificarWindows1252(datos)
}

// detectarLineaSep reconoce la directiva «sep=;» que agregó Excel al inicio.
func detectarLineaSep(contenido string) (rune, string, bool) {
	fin := strings.IndexAny(contenido, "\r\n")
	primera := contenido
	resto := ""
	if fin >= 0 {
		primera = contenido[:fin]
		resto = contenido[fin:]
		resto = strings.TrimPrefix(resto, "\r")
		resto = strings.TrimPrefix(resto, "\n")
	}
	if len(primera) == 5 && strings.EqualFold(primera[:4], "sep=") {
		switch primera[4] {
		case ';', ',', '\t':
			return rune(primera[4]), resto, true
		}
	}
	return 0, "", false
}

func detectarSeparador(contenido string) rune {
	var puntoYComa, coma, tabulador int
	enComillas := false
	for i := 0; i < len(contenido); i++ {
		switch contenido[i] {
		case '"':
			if enComillas && i+1 < len(contenido) && contenido[i+1] == '"' {
				i++
				continue
			}
			enComillas = !enComillas
		case '\n', '\r':
			if !enComillas {
				goto fin
			}
		case ';':
			if !enComillas {
				puntoYComa++
			}
		case ',':
			if !enComillas {
				coma++
			}
		case '\t':
			if !enComillas {
				tabulador++
			}
		}
	}
fin:
	mejor := ','
	maximo := coma
	if puntoYComa > maximo {
		mejor = ';'
		maximo = puntoYComa
	}
	if tabulador > maximo {
		mejor = '\t'
	}
	return mejor
}

func esSoloDigitos(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func limpiarTexto(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	return strings.TrimSpace(s)
}

func normalizarCodigoBarras(valor string) (codigo string, upcRellenado bool, err error) {
	original := limpiarTexto(valor)
	if original == "" {
		return "", false, errors.New("El código de barras es obligatorio.")
	}
	v := strings.TrimSpace(strings.TrimPrefix(original, "'"))
	v = strings.Join(strings.Fields(v), "")
	if strings.HasSuffix(v, ".0") {
		sinDecimal := strings.TrimSuffix(v, ".0")
		if esSoloDigitos(sinDecimal) {
			v = sinDecimal
		}
	}
	if !esSoloDigitos(v) {
		mensaje := fmt.Sprintf("El código de barras «%s» no es válido: debe contener solo dígitos (13 dígitos EAN-13 o 12 de UPC-A).", original)
		if strings.ContainsAny(v, "eE") {
			mensaje += " Si la planilla lo muestra en notación científica, formatea la columna como texto y vuelve a exportar."
		}
		return "", false, errors.New(mensaje)
	}
	switch len(v) {
	case 13:
		return v, false, nil
	case 12:
		return "0" + v, true, nil
	default:
		return "", false, fmt.Errorf("El código de barras «%s» debe tener 13 dígitos (o 12 de UPC-A); tiene %d.", original, len(v))
	}
}

func normalizarConUnSeparador(s string, sep byte) (string, error) {
	partes := strings.Split(s, string(sep))
	if len(partes) == 2 {
		izq, der := partes[0], partes[1]
		if izq == "" || der == "" {
			return "", errors.New("formato numérico inválido")
		}
		// «1.990» o «1,990»: tres dígitos a la derecha y hasta tres a la
		// izquierda se interpretan como separador de miles (precios en CLP).
		// Si la parte izquierda es «0» (p. ej. «0,500») es decimal.
		if len(der) == 3 && len(izq) >= 1 && len(izq) <= 3 && !strings.HasPrefix(izq, "0") {
			return izq + der, nil
		}
		return izq + "." + der, nil
	}
	if len(partes[0]) < 1 || len(partes[0]) > 3 || strings.HasPrefix(partes[0], "0") {
		return "", errors.New("formato numérico inválido")
	}
	for _, parte := range partes[1:] {
		if len(parte) != 3 {
			return "", errors.New("formato numérico inválido")
		}
	}
	return strings.Join(partes, ""), nil
}

func normalizarSeparadoresNumericos(s string) (string, error) {
	punto := strings.Count(s, ".")
	coma := strings.Count(s, ",")
	switch {
	case punto > 0 && coma > 0:
		// El último separador que aparece es el decimal; el otro agrupa miles.
		if strings.LastIndex(s, ",") > strings.LastIndex(s, ".") {
			s = strings.ReplaceAll(s, ".", "")
			s = strings.ReplaceAll(s, ",", ".")
		} else {
			s = strings.ReplaceAll(s, ",", "")
		}
		if strings.Count(s, ".") > 1 || strings.HasPrefix(s, ".") || strings.HasSuffix(s, ".") {
			return "", errors.New("formato numérico inválido")
		}
		return s, nil
	case coma > 0:
		return normalizarConUnSeparador(s, ',')
	case punto > 0:
		return normalizarConUnSeparador(s, '.')
	default:
		return s, nil
	}
}

// parsearNumeroDecimal acepta números con punto o coma decimal, separadores de
// miles, símbolos de moneda comunes y espacios (incluido el espacio duro).
func parsearNumeroDecimal(valor string) (float64, error) {
	original := strings.TrimSpace(valor)
	if original == "" {
		return 0, errors.New("valor vacío")
	}
	var b strings.Builder
	for _, r := range original {
		if unicode.IsSpace(r) || r == '$' || r == '€' || r == '£' {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	s := b.String()
	for _, sufijo := range []string{"clp", "usd"} {
		if strings.HasSuffix(s, sufijo) && len(s) > len(sufijo) {
			s = strings.TrimSuffix(s, sufijo)
			break
		}
	}
	if s == "" {
		return 0, errors.New("valor vacío")
	}
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9', r == '.', r == ',':
		case (r == '-' || r == '+') && i == 0:
		default:
			return 0, errors.New("carácter inválido")
		}
	}
	negativo := false
	if s[0] == '-' || s[0] == '+' {
		negativo = s[0] == '-'
		s = s[1:]
	}
	if s == "" || !strings.ContainsAny(s, "0123456789") {
		return 0, errors.New("valor inválido")
	}
	normalizado, err := normalizarSeparadoresNumericos(s)
	if err != nil {
		return 0, err
	}
	if negativo {
		normalizado = "-" + normalizado
	}
	n, err := strconv.ParseFloat(normalizado, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, errors.New("valor inválido")
	}
	return n, nil
}

func parsearCantidad(valor, etiqueta string) (int, error) {
	n, err := parsearNumeroDecimal(valor)
	if err != nil {
		return 0, fmt.Errorf("%s «%s» no es un número válido.", etiqueta, strings.TrimSpace(valor))
	}
	if n < 0 || n != math.Trunc(n) || n > maxStock {
		return 0, fmt.Errorf("%s debe ser un número entero entre 0 y %d.", etiqueta, maxStock)
	}
	return int(n), nil
}

func parsearEstado(valor string) (bool, error) {
	switch normalizarEncabezado(valor) {
	case "activo", "activa", "active", "1", "si", "true", "yes", "habilitado", "habilitada", "vigente", "on":
		return true, nil
	case "inactivo", "inactiva", "inactive", "0", "no", "false", "deshabilitado", "deshabilitada", "descontinuado", "descontinuada", "baja", "off":
		return false, nil
	default:
		return false, fmt.Errorf("Estado inválido: «%s» (usa Activo o Inactivo).", strings.TrimSpace(valor))
	}
}

func parsearProductoImportado(fila int, valores map[string]string) ProductoImportado {
	p := ProductoImportado{Fila: fila}
	agregarError := func(mensaje string) {
		p.Errores = append(p.Errores, mensaje)
	}

	codigo, upcRellenado, err := normalizarCodigoBarras(valores[colCodigoBarras])
	if err != nil {
		agregarError(err.Error())
	} else {
		p.CodigoBarras = codigo
		if upcRellenado {
			p.Avisos = append(p.Avisos, "Se agregó un 0 inicial al código UPC-A de 12 dígitos.")
		}
	}

	p.Nombre = limpiarTexto(valores[colNombre])
	if p.Nombre == "" {
		agregarError("El nombre es obligatorio.")
	} else if utf8.RuneCountInString(p.Nombre) > maxLargoNombre {
		agregarError(fmt.Sprintf("El nombre no puede superar los %d caracteres.", maxLargoNombre))
	}

	p.Descripcion = limpiarTexto(valores[colDescripcion])
	if utf8.RuneCountInString(p.Descripcion) > maxLargoDescripcion {
		agregarError(fmt.Sprintf("La descripción no puede superar los %d caracteres.", maxLargoDescripcion))
	}

	p.Categoria = limpiarTexto(valores[colCategoria])
	if utf8.RuneCountInString(p.Categoria) > maxLargoCategoria {
		agregarError(fmt.Sprintf("La categoría no puede superar los %d caracteres.", maxLargoCategoria))
	}

	p.Marca = limpiarTexto(valores[colMarca])
	if utf8.RuneCountInString(p.Marca) > maxLargoMarca {
		agregarError(fmt.Sprintf("La marca no puede superar los %d caracteres.", maxLargoMarca))
	}

	precioCrudo := limpiarTexto(valores[colPrecio])
	if precioCrudo == "" {
		agregarError("El precio es obligatorio.")
	} else if precio, err := parsearNumeroDecimal(precioCrudo); err != nil {
		agregarError(fmt.Sprintf("El precio «%s» no es un número válido.", precioCrudo))
	} else if precio <= 0 {
		agregarError("El precio debe ser mayor a cero.")
	} else if precio > maxPrecio {
		agregarError("El precio es demasiado alto.")
	} else {
		p.Precio = precio
	}

	if stockCrudo := limpiarTexto(valores[colStock]); stockCrudo != "" {
		stock, err := parsearCantidad(stockCrudo, "El stock")
		if err != nil {
			agregarError(err.Error())
		} else {
			p.Stock = stock
			p.StockPresente = true
		}
	}

	if minimoCrudo := limpiarTexto(valores[colStockMinimo]); minimoCrudo != "" {
		minimo, err := parsearCantidad(minimoCrudo, "El stock mínimo")
		if err != nil {
			agregarError(err.Error())
		} else {
			p.StockMinimo = minimo
			p.StockMinimoPresente = true
		}
	}

	p.Unidad = limpiarTexto(valores[colUnidad])
	if utf8.RuneCountInString(p.Unidad) > maxLargoUnidad {
		agregarError(fmt.Sprintf("La unidad no puede superar los %d caracteres.", maxLargoUnidad))
	}

	if estadoCrudo := limpiarTexto(valores[colEstado]); estadoCrudo != "" {
		estado, err := parsearEstado(estadoCrudo)
		if err != nil {
			agregarError(err.Error())
		} else {
			p.Estado = &estado
		}
	}

	return p
}

// ParsearCSVInventario interpreta un CSV de inventario proveniente de GoMarket
// u otro sistema POS: detecta codificación, separador y encabezados (con alias
// en español e inglés) y valida cada fila sin tocar la base de datos.
func ParsearCSVInventario(contenido []byte) (*ArchivoImportado, error) {
	if len(bytes.TrimSpace(contenido)) == 0 {
		return nil, errors.New("El archivo está vacío.")
	}
	if bytes.HasPrefix(contenido, []byte("PK\x03\x04")) {
		return nil, errors.New("El archivo parece ser un Excel (.xlsx). Ábrelo en Excel, guárdalo como «CSV UTF-8 (delimitado por comas)» y vuelve a intentarlo.")
	}
	if bytes.HasPrefix(contenido, []byte{0xD0, 0xCF, 0x11, 0xE0}) {
		return nil, errors.New("El archivo parece ser un Excel antiguo (.xls). Ábrelo en Excel, guárdalo como CSV y vuelve a intentarlo.")
	}
	decodificado := decodificarContenido(contenido)
	desplazamiento := 0
	separadorForzado, resto, tieneSep := detectarLineaSep(decodificado)
	if tieneSep {
		decodificado = resto
		desplazamiento = 1
	}
	if strings.TrimSpace(decodificado) == "" {
		return nil, errors.New("El archivo está vacío.")
	}
	separador := detectarSeparador(decodificado)
	if tieneSep {
		separador = separadorForzado
	}

	reader := csv.NewReader(strings.NewReader(decodificado))
	reader.Comma = separador
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	reader.ReuseRecord = false

	var encabezados []string
	lineaEncabezado := 0
	for {
		registro, err := reader.Read()
		if err == io.EOF {
			return nil, errors.New("El archivo no tiene encabezados.")
		}
		if err != nil {
			return nil, fmt.Errorf("No se pudo leer el archivo CSV: %v", err)
		}
		vacio := true
		for _, celda := range registro {
			if strings.TrimSpace(celda) != "" {
				vacio = false
				break
			}
		}
		if vacio {
			continue
		}
		encabezados = registro
		if linea, _ := reader.FieldPos(0); linea > 0 {
			lineaEncabezado = linea + desplazamiento
		}
		break
	}

	type candidato struct {
		indice     int
		encabezado string
	}
	candidatos := map[string][3][]candidato{}
	ignoradas := make([]string, 0)
	for i, encabezado := range encabezados {
		limpio := strings.TrimSpace(encabezado)
		normalizado := normalizarEncabezado(limpio)
		if normalizado == "" {
			continue
		}
		alias, ok := aliasPorEncabezado[normalizado]
		if !ok {
			ignoradas = append(ignoradas, limpio)
			continue
		}
		grupo := candidatos[alias.campo]
		grupo[alias.prioridad] = append(grupo[alias.prioridad], candidato{indice: i, encabezado: limpio})
		candidatos[alias.campo] = grupo
	}

	seleccion := map[string]int{}
	detectadas := map[string]string{}
	for _, campo := range columnasExportacion {
		grupos := candidatos[campo]
		for prioridad := 0; prioridad < 3; prioridad++ {
			if len(grupos[prioridad]) == 0 {
				continue
			}
			if len(grupos[prioridad]) > 1 {
				return nil, fmt.Errorf(
					"El archivo tiene más de una columna para %s: «%s» y «%s».",
					etiquetaColumna(campo), grupos[prioridad][0].encabezado, grupos[prioridad][1].encabezado,
				)
			}
			seleccion[campo] = grupos[prioridad][0].indice
			detectadas[campo] = grupos[prioridad][0].encabezado
			for peor := prioridad + 1; peor < 3; peor++ {
				for _, candidatoPeor := range grupos[peor] {
					ignoradas = append(ignoradas, candidatoPeor.encabezado)
				}
			}
			break
		}
	}

	faltantes := make([]string, 0)
	for _, campo := range columnasObligatoriasImportacion {
		if _, ok := seleccion[campo]; !ok {
			faltantes = append(faltantes, etiquetaColumna(campo))
		}
	}
	if len(faltantes) > 0 {
		return nil, fmt.Errorf(
			"Faltan columnas obligatorias en el archivo (fila %d): %s. Descarga la plantilla para ver el formato esperado.",
			lineaEncabezado, strings.Join(faltantes, ", "),
		)
	}

	filas := make([]ProductoImportado, 0)
	for {
		registro, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("No se pudo leer el archivo CSV: %v", err)
		}
		vacio := true
		for _, celda := range registro {
			if strings.TrimSpace(celda) != "" {
				vacio = false
				break
			}
		}
		if vacio {
			continue
		}
		if len(filas) >= maxImportFilas {
			return nil, fmt.Errorf("El archivo supera el máximo de %d filas.", maxImportFilas)
		}
		linea, _ := reader.FieldPos(0)
		linea += desplazamiento
		valores := make(map[string]string, len(seleccion))
		for campo, indice := range seleccion {
			if indice < len(registro) {
				valores[campo] = registro[indice]
			}
		}
		filas = append(filas, parsearProductoImportado(linea, valores))
	}
	if len(filas) == 0 {
		return nil, errors.New("El archivo no contiene productos para importar.")
	}

	return &ArchivoImportado{
		Columnas: ColumnasImportacion{
			Detectadas: detectadas,
			Ignoradas:  ignoradas,
		},
		Filas: filas,
	}, nil
}
