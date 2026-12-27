package inventario

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"backend/internal/testdb"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func routerIntercambio(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	ctrl := NewInventarioController(db)
	router.GET("/inventario/exportar", ctrl.ExportarInventario)
	router.GET("/inventario/importar/plantilla", ctrl.DescargarPlantillaImportacion)
	router.POST("/inventario/importar/previsualizar", ctrl.PrevisualizarImportacion)
	router.POST("/inventario/importar", ctrl.ImportarInventario)
	return router
}

func solicitudMultipart(t *testing.T, ruta, nombreArchivo string, contenido []byte, campos map[string]string) *http.Request {
	t.Helper()
	var cuerpo bytes.Buffer
	writer := multipart.NewWriter(&cuerpo)
	if nombreArchivo != "" {
		parte, err := writer.CreateFormFile("archivo", nombreArchivo)
		require.NoError(t, err)
		_, err = parte.Write(contenido)
		require.NoError(t, err)
	}
	for clave, valor := range campos {
		require.NoError(t, writer.WriteField(clave, valor))
	}
	require.NoError(t, writer.Close())
	req, err := http.NewRequest(http.MethodPost, ruta, &cuerpo)
	require.NoError(t, err)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestExportarYPlantillaInventario(t *testing.T) {
	db := testdb.NuevaBase(t, &Categoria{}, &Producto{})
	categoria := crearCategoriaImportacion(t, db, "Bebidas")
	crearProductoImportacion(t, db, Producto{
		Nombre:       "Café",
		Precio:       1990.5,
		Stock:        4,
		StockMinimo:  2,
		CodigoBarras: "7801234567890",
		Unidad:       "unidades",
		Estado:       true,
		CategoriaID:  categoria.ID,
	})
	crearProductoImportacion(t, db, Producto{
		Nombre:       "Descontinuado",
		Precio:       500,
		Stock:        0,
		CodigoBarras: "7801234567891",
		Unidad:       "unidades",
		Estado:       false,
		CategoriaID:  categoria.ID,
	})

	router := routerIntercambio(db)

	// Formato por defecto: Excel (BOM, «;» y coma decimal).
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/inventario/exportar", nil))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "text/csv")
	assert.Contains(t, w.Header().Get("Content-Disposition"), `attachment; filename="inventario_gomarket_`)
	cuerpo := w.Body.Bytes()
	assert.True(t, bytes.HasPrefix(cuerpo, []byte{0xEF, 0xBB, 0xBF}))
	texto := string(cuerpo)
	assert.Contains(t, texto, "codigo_barras;nombre;descripcion;categoria;marca;precio;stock;stock_minimo;unidad;estado\r\n")
	assert.Contains(t, texto, "7801234567890;Café;;Bebidas;;1990,5;4;2;unidades;Activo\r\n")
	assert.Contains(t, texto, "7801234567891;Descontinuado;;Bebidas;;500;0;5;unidades;Inactivo\r\n")
	assert.Less(t, strings.Index(texto, "Café"), strings.Index(texto, "Descontinuado"), "orden alfabético por nombre")

	// Formato estándar.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/inventario/exportar?formato=estandar", nil))
	require.Equal(t, http.StatusOK, w.Code)
	estandar := w.Body.String()
	assert.False(t, strings.HasPrefix(estandar, "\xEF\xBB\xBF"))
	assert.Contains(t, estandar, "codigo_barras,nombre,descripcion,categoria,marca,precio,stock,stock_minimo,unidad,estado\r\n")
	assert.Contains(t, estandar, "7801234567890,Café,,Bebidas,,1990.5,4,2,unidades,Activo\r\n")

	// Formato inválido.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/inventario/exportar?formato=xml", nil))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Formato de exportación inválido")

	// Plantilla.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/inventario/importar/plantilla", nil))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Disposition"), `plantilla_inventario_gomarket.csv`)
	assert.Equal(t, "codigo_barras;nombre;descripcion;categoria;marca;precio;stock;stock_minimo;unidad;estado\r\n", string(w.Body.Bytes()[3:]))
}

func TestPrevisualizarEImportarInventarioHTTP(t *testing.T) {
	db := testdb.NuevaBase(t, &Categoria{}, &Producto{})
	bebidas := crearCategoriaImportacion(t, db, "Bebidas")
	existente := crearProductoImportacion(t, db, Producto{
		Nombre:       "Agua",
		Stock:        10,
		StockMinimo:  3,
		Precio:       1000,
		CodigoBarras: "7800000000001",
		Unidad:       "unidades",
		Estado:       true,
		CategoriaID:  bebidas.ID,
	})
	router := routerIntercambio(db)

	csv := "codigo_barras;nombre;precio;stock;categoria\r\n" +
		"7800000000001;Agua Actualizada;1.200;5;Bebidas\r\n" +
		"7800000000002;Jugo;1.500;8;Jugos\r\n"

	// Vista previa: no modifica la base.
	w := httptest.NewRecorder()
	router.ServeHTTP(w, solicitudMultipart(t, "/inventario/importar/previsualizar", "inventario.csv", []byte(csv), map[string]string{
		"actualizar_existentes": "true",
		"sumar_stock":           "true",
	}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var preview ResultadoImportacion
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &preview))
	assert.Equal(t, ResumenImportacion{Total: 2, Crear: 1, Actualizar: 1, Omitir: 0, Errores: 0, CategoriasNuevas: 1}, preview.Resumen)
	assert.Equal(t, []string{"Jugos"}, preview.CategoriasNuevas)
	require.Len(t, preview.Filas, 2)
	require.NotNil(t, preview.Filas[0].StockResultante)
	assert.Equal(t, 15, *preview.Filas[0].StockResultante)
	var total int64
	require.NoError(t, db.Model(&Producto{}).Count(&total).Error)
	assert.Equal(t, int64(1), total)

	// Importación real.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, solicitudMultipart(t, "/inventario/importar", "inventario.csv", []byte(csv), map[string]string{
		"actualizar_existentes": "true",
		"sumar_stock":           "true",
	}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resultado ResultadoImportacion
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resultado))
	assert.Equal(t, preview.Resumen, resultado.Resumen)

	var actualizado Producto
	require.NoError(t, db.First(&actualizado, "id = ?", existente.ID).Error)
	assert.Equal(t, "Agua Actualizada", actualizado.Nombre)
	assert.Equal(t, 15, actualizado.Stock)
	assert.Equal(t, 1200.0, actualizado.Precio)

	var nuevo Producto
	require.NoError(t, db.Preload("Categoria").First(&nuevo, "codigo_barras = ?", "7800000000002").Error)
	assert.Equal(t, 8, nuevo.Stock)
	assert.Equal(t, "Jugos", nuevo.Categoria.NombreCategoria)
}

func TestImportarInventarioHTTP_OpcionesPorDefectoYOmitir(t *testing.T) {
	db := testdb.NuevaBase(t, &Categoria{}, &Producto{})
	bebidas := crearCategoriaImportacion(t, db, "Bebidas")
	existente := crearProductoImportacion(t, db, Producto{
		Nombre:       "Original",
		Stock:        10,
		StockMinimo:  3,
		Precio:       1000,
		CodigoBarras: "7800000000001",
		Unidad:       "unidades",
		Estado:       true,
		CategoriaID:  bebidas.ID,
	})
	router := routerIntercambio(db)

	csv := "codigo_barras,nombre,precio,stock\n7800000000001,Otro Nombre,9999,99\n"
	// Sin campos de opciones: actualizar_existentes=true por defecto y
	// sumar_stock=false (el stock del archivo reemplaza al actual).
	w := httptest.NewRecorder()
	router.ServeHTTP(w, solicitudMultipart(t, "/inventario/importar", "productos.csv", []byte(csv), nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var actualizado Producto
	require.NoError(t, db.First(&actualizado, "id = ?", existente.ID).Error)
	assert.Equal(t, "Otro Nombre", actualizado.Nombre)
	assert.Equal(t, 99, actualizado.Stock)

	// actualizar_existentes=false: omite y no crea nada.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, solicitudMultipart(t, "/inventario/importar", "productos.csv", []byte(csv), map[string]string{
		"actualizar_existentes": "0",
	}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resultado ResultadoImportacion
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resultado))
	assert.Equal(t, 1, resultado.Resumen.Omitir)
	assert.Equal(t, AccionOmitir, resultado.Filas[0].Accion)
}

func TestImportarInventarioHTTP_ErroresYSolicitudesInvalidas(t *testing.T) {
	db := testdb.NuevaBase(t, &Categoria{}, &Producto{})
	router := routerIntercambio(db)

	// Archivo con filas inválidas: 422 con detalle y sin cambios.
	csvMalo := "codigo_barras;nombre;precio;stock\r\n7800000000001;Bien;1000;5\r\n7800000000002;Mal;abc;5\r\n"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, solicitudMultipart(t, "/inventario/importar", "inventario.csv", []byte(csvMalo), nil))
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	var respuesta struct {
		Error   string             `json:"error"`
		Resumen ResumenImportacion `json:"resumen"`
		Filas   []FilaResultado    `json:"filas"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &respuesta))
	assert.Contains(t, respuesta.Error, "1 fila con errores")
	assert.Equal(t, 1, respuesta.Resumen.Errores)
	require.Len(t, respuesta.Filas, 2)
	assert.Equal(t, AccionError, respuesta.Filas[1].Accion)
	assert.NotEmpty(t, respuesta.Filas[1].Errores)
	var total int64
	require.NoError(t, db.Model(&Producto{}).Count(&total).Error)
	assert.Equal(t, int64(0), total)

	// Sin archivo adjunto.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, solicitudMultipart(t, "/inventario/importar/previsualizar", "", nil, map[string]string{"sumar_stock": "true"}))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Debes adjuntar un archivo CSV")

	// Petición que no es multipart.
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/inventario/importar", strings.NewReader(`{"archivo":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// CSV vacío.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, solicitudMultipart(t, "/inventario/importar", "vacio.csv", []byte("   \r\n"), nil))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "vacío")

	// CSV sin columnas obligatorias.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, solicitudMultipart(t, "/inventario/importar", "malo.csv", []byte("nombre;precio\r\nProducto;1000\r\n"), nil))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Faltan columnas obligatorias")

	// Archivo demasiado grande (> 5 MB).
	grande := bytes.Repeat([]byte("A"), maxImportBytes+1)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, solicitudMultipart(t, "/inventario/importar/previsualizar", "grande.csv", grande, nil))
	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "5 MB")
}
