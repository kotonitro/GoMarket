package inventario

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	margenCuerpoImportacion   = 1 << 20
	mensajeTamanoImportacion  = "El archivo supera el tamaño máximo permitido (5 MB)."
	mensajeTamanoInesperado   = "No se pudo leer el archivo adjunto."
	formatoExportacionDefault = string(FormatoExportacionExcel)
)

type errorSolicitud struct {
	Status  int
	Mensaje string
}

func (e *errorSolicitud) Error() string { return e.Mensaje }

func responderErrorSolicitud(c *gin.Context, err error) bool {
	var solicitud *errorSolicitud
	if errors.As(err, &solicitud) {
		c.JSON(solicitud.Status, gin.H{"error": solicitud.Mensaje})
		return true
	}
	return false
}

func responderCSV(c *gin.Context, nombreArchivo string, contenido []byte) {
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, nombreArchivo))
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/csv; charset=utf-8", contenido)
}

// ExportarInventario descarga el catálogo completo en CSV (incluye productos
// descontinuados con su estado para permitir respaldos y migraciones).
func (ctrl *InventarioController) ExportarInventario(c *gin.Context) {
	formato := FormatoExportacion(strings.ToLower(strings.TrimSpace(c.DefaultQuery("formato", formatoExportacionDefault))))
	if _, ok := opcionesFormatoCSVDe(formato); !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Formato de exportación inválido. Usa «excel» o «estandar»."})
		return
	}
	var productos []Producto
	if err := ctrl.db.Preload("Categoria").Order("nombre ASC, id ASC").Find(&productos).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo obtener el inventario para exportar."})
		return
	}
	contenido, err := EscribirCSVExportacion(productos, formato)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo generar el archivo de inventario."})
		return
	}
	nombreArchivo := fmt.Sprintf("inventario_gomarket_%s.csv", time.Now().Format("20060102_150405"))
	responderCSV(c, nombreArchivo, contenido)
}

// DescargarPlantillaImportacion entrega un CSV solo con los encabezados
// canónicos para que el usuario complete su inventario.
func (ctrl *InventarioController) DescargarPlantillaImportacion(c *gin.Context) {
	contenido, err := EscribirPlantillaCSV()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo generar la plantilla de importación."})
		return
	}
	responderCSV(c, "plantilla_inventario_gomarket.csv", contenido)
}

func esErrorTamano(err error) bool {
	if err == nil {
		return false
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "request body too large")
}

func parsearBooleanoFormulario(valor string, porDefecto bool) bool {
	switch strings.ToLower(strings.TrimSpace(valor)) {
	case "":
		return porDefecto
	case "1", "true", "on", "si", "sí", "yes":
		return true
	default:
		return false
	}
}

func leerImportacion(c *gin.Context) (*ArchivoImportado, OpcionesImportacion, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportBytes+margenCuerpoImportacion)
	archivo, _, err := c.Request.FormFile("archivo")
	if err != nil {
		if esErrorTamano(err) {
			return nil, OpcionesImportacion{}, &errorSolicitud{Status: http.StatusRequestEntityTooLarge, Mensaje: mensajeTamanoImportacion}
		}
		return nil, OpcionesImportacion{}, &errorSolicitud{Status: http.StatusBadRequest, Mensaje: "Debes adjuntar un archivo CSV en el campo «archivo»."}
	}
	defer archivo.Close()

	contenido, err := io.ReadAll(io.LimitReader(archivo, maxImportBytes+1))
	if err != nil {
		if esErrorTamano(err) {
			return nil, OpcionesImportacion{}, &errorSolicitud{Status: http.StatusRequestEntityTooLarge, Mensaje: mensajeTamanoImportacion}
		}
		return nil, OpcionesImportacion{}, &errorSolicitud{Status: http.StatusBadRequest, Mensaje: mensajeTamanoInesperado}
	}
	if len(contenido) > maxImportBytes {
		return nil, OpcionesImportacion{}, &errorSolicitud{Status: http.StatusRequestEntityTooLarge, Mensaje: mensajeTamanoImportacion}
	}

	opciones := OpcionesImportacion{
		ActualizarExistentes: parsearBooleanoFormulario(c.PostForm("actualizar_existentes"), true),
		SumarStock:           parsearBooleanoFormulario(c.PostForm("sumar_stock"), false),
	}
	archivoImportado, err := ParsearCSVInventario(contenido)
	if err != nil {
		return nil, opciones, &errorSolicitud{Status: http.StatusBadRequest, Mensaje: err.Error()}
	}
	return archivoImportado, opciones, nil
}

// PrevisualizarImportacion analiza el CSV y devuelve el plan sin modificar la BD.
func (ctrl *InventarioController) PrevisualizarImportacion(c *gin.Context) {
	archivo, opciones, err := leerImportacion(c)
	if err != nil {
		if responderErrorSolicitud(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": mensajeTamanoInesperado})
		return
	}
	resultado, err := PlanificarImportacion(ctrl.db, archivo, opciones)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo analizar el archivo de inventario."})
		return
	}
	c.JSON(http.StatusOK, resultado)
}

// ImportarInventario aplica el CSV de forma atómica: si hay errores no guarda nada.
func (ctrl *InventarioController) ImportarInventario(c *gin.Context) {
	archivo, opciones, err := leerImportacion(c)
	if err != nil {
		if responderErrorSolicitud(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": mensajeTamanoInesperado})
		return
	}
	resultado, err := EjecutarImportacion(ctrl.db, archivo, opciones)
	if err != nil {
		var conErrores *ErrorImportacionConErrores
		if errors.As(err, &conErrores) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{
				"error":             conErrores.Error(),
				"resumen":           conErrores.Resultado.Resumen,
				"columnas":          conErrores.Resultado.Columnas,
				"categorias_nuevas": conErrores.Resultado.CategoriasNuevas,
				"filas":             conErrores.Resultado.Filas,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo completar la importación del inventario."})
		return
	}
	c.JSON(http.StatusOK, resultado)
}
