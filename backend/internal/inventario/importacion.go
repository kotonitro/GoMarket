package inventario

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// Serializa importaciones concurrentes para no duplicar categorías ni
	// pisar el mismo catálogo con dos cargas simultáneas.
	claveBloqueoImportacion int64 = 0x474F4D4B

	categoriaPorDefecto   = "Sin categoría"
	stockMinimoPorDefecto = 5
	unidadPorDefecto      = "unidades"
)

const (
	AccionCrear      = "crear"
	AccionActualizar = "actualizar"
	AccionOmitir     = "omitir"
	AccionError      = "error"
)

// OpcionesImportacion controla cómo se aplican las filas a productos ya existentes.
type OpcionesImportacion struct {
	ActualizarExistentes bool `json:"actualizar_existentes"`
	SumarStock           bool `json:"sumar_stock"`
}

type ResumenImportacion struct {
	Total            int `json:"total"`
	Crear            int `json:"crear"`
	Actualizar       int `json:"actualizar"`
	Omitir           int `json:"omitir"`
	Errores          int `json:"errores"`
	CategoriasNuevas int `json:"categorias_nuevas"`
}

type FilaResultado struct {
	Fila            int      `json:"fila"`
	Accion          string   `json:"accion"`
	CodigoBarras    string   `json:"codigo_barras"`
	Nombre          string   `json:"nombre"`
	Categoria       string   `json:"categoria"`
	Precio          float64  `json:"precio"`
	StockImportado  *int     `json:"stock_importado,omitempty"`
	StockResultante *int     `json:"stock_resultante,omitempty"`
	Estado          string   `json:"estado,omitempty"`
	Errores         []string `json:"errores,omitempty"`
	Avisos          []string `json:"avisos,omitempty"`
}

// ResultadoImportacion es la vista previa o el resultado de una importación.
type ResultadoImportacion struct {
	Resumen          ResumenImportacion  `json:"resumen"`
	Columnas         ColumnasImportacion `json:"columnas"`
	CategoriasNuevas []string            `json:"categorias_nuevas"`
	Filas            []FilaResultado     `json:"filas"`
}

// ErrorImportacionConErrores indica que el archivo se analizó pero tiene filas
// inválidas, por lo que no se aplicó ningún cambio.
type ErrorImportacionConErrores struct {
	Resultado *ResultadoImportacion
}

func (e *ErrorImportacionConErrores) Error() string {
	n := e.Resultado.Resumen.Errores
	if n == 1 {
		return "El archivo contiene 1 fila con errores; corrige el CSV y vuelve a intentarlo."
	}
	return fmt.Sprintf("El archivo contiene %d filas con errores; corrige el CSV y vuelve a intentarlo.", n)
}

type accionPlan struct {
	accion          string
	productoID      string
	categoriaNombre string
	nombre          string
	descripcion     string
	marca           string
	precio          float64
	stock           int
	stockMinimo     int
	unidad          string
	codigoBarras    string
	estado          bool
}

type planImportacion struct {
	resultado          *ResultadoImportacion
	acciones           []accionPlan
	categoriasPorClave map[string]Categoria
	nuevasCategorias   []string
}

func claveCategoria(nombre string) string {
	return strings.ToLower(strings.TrimSpace(nombre))
}

func estadoTexto(estado bool) string {
	if estado {
		return "Activo"
	}
	return "Inactivo"
}

func valorSiVacio(nuevo, actual string) string {
	if nuevo != "" {
		return nuevo
	}
	return actual
}

func construirPlan(db *gorm.DB, archivo *ArchivoImportado, opciones OpcionesImportacion, bloquear bool) (*planImportacion, error) {
	filas := archivo.Filas
	n := len(filas)

	columnas := ColumnasImportacion{
		Detectadas: make(map[string]string, len(archivo.Columnas.Detectadas)),
		Ignoradas:  make([]string, 0, len(archivo.Columnas.Ignoradas)),
	}
	for campo, encabezado := range archivo.Columnas.Detectadas {
		columnas.Detectadas[campo] = encabezado
	}
	columnas.Ignoradas = append(columnas.Ignoradas, archivo.Columnas.Ignoradas...)

	resultado := &ResultadoImportacion{
		Columnas:         columnas,
		CategoriasNuevas: make([]string, 0),
		Filas:            make([]FilaResultado, n),
	}

	erroresPorFila := make([][]string, n)
	for i := range filas {
		if len(filas[i].Errores) > 0 {
			erroresPorFila[i] = append(erroresPorFila[i], filas[i].Errores...)
		}
	}

	// Códigos duplicados dentro del archivo: se marca la segunda aparición.
	primeraAparicion := make(map[string]int)
	for i := range filas {
		codigo := filas[i].CodigoBarras
		if codigo == "" {
			continue
		}
		if primero, ok := primeraAparicion[codigo]; ok {
			erroresPorFila[i] = append(erroresPorFila[i], fmt.Sprintf(
				"Código de barras duplicado en el archivo (ya aparece en la fila %d).",
				filas[primero].Fila,
			))
			continue
		}
		primeraAparicion[codigo] = i
	}

	// Productos existentes (activos e inactivos) indexados por código de barras.
	codigos := make([]string, 0, len(primeraAparicion))
	for codigo := range primeraAparicion {
		codigos = append(codigos, codigo)
	}
	existentesPorCodigo := make(map[string]*Producto, len(codigos))
	if len(codigos) > 0 {
		consulta := db.Preload("Categoria")
		if bloquear {
			consulta = consulta.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		var encontrados []Producto
		if err := consulta.Where("codigo_barras IN ?", codigos).Order("id ASC").Find(&encontrados).Error; err != nil {
			return nil, err
		}
		conteo := make(map[string]int, len(encontrados))
		for i := range encontrados {
			conteo[encontrados[i].CodigoBarras]++
		}
		for i := range encontrados {
			if conteo[encontrados[i].CodigoBarras] == 1 {
				producto := encontrados[i]
				existentesPorCodigo[producto.CodigoBarras] = &producto
			}
		}
		for i := range filas {
			if codigo := filas[i].CodigoBarras; codigo != "" && conteo[codigo] > 1 {
				erroresPorFila[i] = append(erroresPorFila[i],
					"Hay más de un producto registrado con este código de barras; corrige el duplicado antes de importar.")
			}
		}
	}

	var categorias []Categoria
	if err := db.Find(&categorias).Error; err != nil {
		return nil, err
	}
	categoriasPorClave := make(map[string]Categoria, len(categorias))
	for _, categoria := range categorias {
		categoriasPorClave[claveCategoria(categoria.NombreCategoria)] = categoria
	}
	nuevasCategorias := make([]string, 0)
	nombresNuevos := make(map[string]string)
	registrarNueva := func(nombre string) {
		clave := claveCategoria(nombre)
		if clave == "" {
			return
		}
		if _, existe := categoriasPorClave[clave]; existe {
			return
		}
		if _, existe := nombresNuevos[clave]; existe {
			return
		}
		nombresNuevos[clave] = nombre
		nuevasCategorias = append(nuevasCategorias, nombre)
	}
	resolverCategoria := func(solicitada string) string {
		if solicitada != "" {
			clave := claveCategoria(solicitada)
			if existente, ok := categoriasPorClave[clave]; ok {
				return existente.NombreCategoria
			}
			if nombre, ok := nombresNuevos[clave]; ok {
				return nombre
			}
			registrarNueva(solicitada)
			return solicitada
		}
		clave := claveCategoria(categoriaPorDefecto)
		if existente, ok := categoriasPorClave[clave]; ok {
			return existente.NombreCategoria
		}
		if nombre, ok := nombresNuevos[clave]; ok {
			return nombre
		}
		registrarNueva(categoriaPorDefecto)
		return categoriaPorDefecto
	}

	acciones := make([]accionPlan, n)
	for i := range filas {
		if len(erroresPorFila[i]) > 0 {
			acciones[i] = accionPlan{accion: AccionError}
			continue
		}
		fila := filas[i]
		actual, existe := existentesPorCodigo[fila.CodigoBarras]
		accion := AccionCrear
		if existe {
			if opciones.ActualizarExistentes {
				accion = AccionActualizar
			} else {
				accion = AccionOmitir
			}
		}

		// Valores finales: los campos opcionales vacíos conservan lo que ya
		// tenía el producto; los nuevos usan los valores por defecto.
		descripcion := fila.Descripcion
		marca := fila.Marca
		stockMinimo := stockMinimoPorDefecto
		unidad := unidadPorDefecto
		estado := true
		stockResultante := 0
		nombreCategoriaActual := categoriaPorDefecto
		if existe {
			descripcion = valorSiVacio(descripcion, actual.Descripcion)
			marca = valorSiVacio(marca, actual.Marca)
			stockMinimo = actual.StockMinimo
			if actual.Unidad != "" {
				unidad = actual.Unidad
			}
			estado = actual.Estado
			stockResultante = actual.Stock
			if actual.Categoria.NombreCategoria != "" {
				nombreCategoriaActual = actual.Categoria.NombreCategoria
			}
		}
		if fila.StockMinimoPresente {
			stockMinimo = fila.StockMinimo
		}
		if fila.Unidad != "" {
			unidad = fila.Unidad
		}
		if fila.Estado != nil {
			estado = *fila.Estado
		}
		if fila.StockPresente {
			switch {
			case existe && accion == AccionActualizar && opciones.SumarStock:
				if fila.Stock > maxStock-stockResultante {
					erroresPorFila[i] = append(erroresPorFila[i],
						fmt.Sprintf("El stock resultante supera el máximo permitido (%d).", maxStock))
					acciones[i] = accionPlan{accion: AccionError}
					continue
				}
				stockResultante += fila.Stock
			case existe && accion == AccionActualizar:
				stockResultante = fila.Stock
			case !existe:
				stockResultante = fila.Stock
			}
		}

		if accion == AccionOmitir {
			acciones[i] = accionPlan{
				accion:          AccionOmitir,
				productoID:      actual.ID,
				categoriaNombre: nombreCategoriaActual,
				nombre:          actual.Nombre,
				descripcion:     actual.Descripcion,
				marca:           actual.Marca,
				precio:          actual.Precio,
				stock:           actual.Stock,
				stockMinimo:     actual.StockMinimo,
				unidad:          unidad,
				codigoBarras:    actual.CodigoBarras,
				estado:          actual.Estado,
			}
			continue
		}

		categoriaFinal := nombreCategoriaActual
		if fila.Categoria != "" || !existe {
			categoriaFinal = resolverCategoria(fila.Categoria)
		}
		registrarNueva(categoriaFinal)

		acciones[i] = accionPlan{
			accion:          accion,
			categoriaNombre: categoriaFinal,
			nombre:          fila.Nombre,
			descripcion:     descripcion,
			marca:           marca,
			precio:          fila.Precio,
			stock:           stockResultante,
			stockMinimo:     stockMinimo,
			unidad:          unidad,
			codigoBarras:    fila.CodigoBarras,
			estado:          estado,
		}
		if existe {
			acciones[i].productoID = actual.ID
		}
	}

	resumen := ResumenImportacion{Total: n, CategoriasNuevas: len(nuevasCategorias)}
	for i := range filas {
		fila := filas[i]
		filaResultado := FilaResultado{
			Fila:         fila.Fila,
			CodigoBarras: fila.CodigoBarras,
			Nombre:       fila.Nombre,
			Categoria:    fila.Categoria,
			Precio:       fila.Precio,
			Avisos:       fila.Avisos,
		}
		if fila.StockPresente {
			stockImportado := fila.Stock
			filaResultado.StockImportado = &stockImportado
		}
		if len(erroresPorFila[i]) > 0 {
			acciones[i] = accionPlan{accion: AccionError}
			filaResultado.Accion = AccionError
			filaResultado.Errores = erroresPorFila[i]
			resumen.Errores++
			resultado.Filas[i] = filaResultado
			continue
		}
		accion := acciones[i]
		filaResultado.Accion = accion.accion
		filaResultado.CodigoBarras = accion.codigoBarras
		filaResultado.Nombre = accion.nombre
		filaResultado.Categoria = accion.categoriaNombre
		filaResultado.Precio = accion.precio
		stockResultante := accion.stock
		filaResultado.StockResultante = &stockResultante
		filaResultado.Estado = estadoTexto(accion.estado)
		switch accion.accion {
		case AccionCrear:
			resumen.Crear++
		case AccionActualizar:
			resumen.Actualizar++
		case AccionOmitir:
			resumen.Omitir++
		}
		resultado.Filas[i] = filaResultado
	}
	resultado.Resumen = resumen
	resultado.CategoriasNuevas = nuevasCategorias

	return &planImportacion{
		resultado:          resultado,
		acciones:           acciones,
		categoriasPorClave: categoriasPorClave,
		nuevasCategorias:   nuevasCategorias,
	}, nil
}

func aplicarPlan(tx *gorm.DB, plan *planImportacion) error {
	idsCategorias := make(map[string]string, len(plan.categoriasPorClave)+len(plan.nuevasCategorias))
	for clave, categoria := range plan.categoriasPorClave {
		idsCategorias[clave] = categoria.ID
	}
	for _, nombre := range plan.nuevasCategorias {
		categoria := Categoria{NombreCategoria: nombre}
		if err := tx.Create(&categoria).Error; err != nil {
			return err
		}
		idsCategorias[claveCategoria(nombre)] = categoria.ID
	}

	for _, accion := range plan.acciones {
		switch accion.accion {
		case AccionCrear:
			categoriaID := idsCategorias[claveCategoria(accion.categoriaNombre)]
			if categoriaID == "" {
				return fmt.Errorf("no se pudo resolver la categoría %q", accion.categoriaNombre)
			}
			producto := Producto{
				Nombre:       accion.nombre,
				Descripcion:  accion.descripcion,
				Stock:        accion.stock,
				StockMinimo:  accion.stockMinimo,
				Precio:       accion.precio,
				Marca:        accion.marca,
				CodigoBarras: accion.codigoBarras,
				Unidad:       accion.unidad,
				Estado:       accion.estado,
				CategoriaID:  categoriaID,
			}
			if err := tx.Create(&producto).Error; err != nil {
				return err
			}
			// GORM omite el valor cero de campos con default (estado=true), así
			// que un producto inactivo creado por importación se corrige aquí.
			if !accion.estado {
				if err := tx.Model(&Producto{}).Where("id = ?", producto.ID).Update("estado", false).Error; err != nil {
					return err
				}
			}
		case AccionActualizar:
			categoriaID := idsCategorias[claveCategoria(accion.categoriaNombre)]
			if categoriaID == "" {
				return fmt.Errorf("no se pudo resolver la categoría %q", accion.categoriaNombre)
			}
			resultado := tx.Model(&Producto{}).Where("id = ?", accion.productoID).Updates(map[string]interface{}{
				"nombre":        accion.nombre,
				"descripcion":   accion.descripcion,
				"stock":         accion.stock,
				"stock_minimo":  accion.stockMinimo,
				"precio":        accion.precio,
				"marca":         accion.marca,
				"codigo_barras": accion.codigoBarras,
				"unidad":        accion.unidad,
				"estado":        accion.estado,
				"categoria_id":  categoriaID,
			})
			if resultado.Error != nil {
				return resultado.Error
			}
			if resultado.RowsAffected != 1 {
				return fmt.Errorf("no se pudo actualizar el producto con código %s", accion.codigoBarras)
			}
		}
	}
	return nil
}

// PlanificarImportacion analiza el archivo contra la base de datos sin aplicar
// cambios y devuelve el plan fila por fila junto con los errores detectados.
func PlanificarImportacion(db *gorm.DB, archivo *ArchivoImportado, opciones OpcionesImportacion) (*ResultadoImportacion, error) {
	plan, err := construirPlan(db, archivo, opciones, false)
	if err != nil {
		return nil, err
	}
	return plan.resultado, nil
}

// EjecutarImportacion valida y aplica el archivo en una sola transacción. Si
// alguna fila tiene errores no se modifica nada (ni productos ni categorías).
func EjecutarImportacion(db *gorm.DB, archivo *ArchivoImportado, opciones OpcionesImportacion) (*ResultadoImportacion, error) {
	var planFinal *planImportacion
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", claveBloqueoImportacion).Error; err != nil {
			return err
		}
		plan, err := construirPlan(tx, archivo, opciones, true)
		if err != nil {
			return err
		}
		if plan.resultado.Resumen.Errores > 0 {
			return &ErrorImportacionConErrores{Resultado: plan.resultado}
		}
		if err := aplicarPlan(tx, plan); err != nil {
			return err
		}
		planFinal = plan
		return nil
	})
	if err != nil {
		var conErrores *ErrorImportacionConErrores
		if errors.As(err, &conErrores) {
			return conErrores.Resultado, conErrores
		}
		return nil, err
	}
	return planFinal.resultado, nil
}
