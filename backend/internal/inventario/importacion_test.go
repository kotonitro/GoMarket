package inventario

import (
	"errors"
	"testing"

	"backend/internal/testdb"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func crearCategoriaImportacion(t *testing.T, db *gorm.DB, nombre string) Categoria {
	t.Helper()
	categoria := Categoria{NombreCategoria: nombre}
	require.NoError(t, db.Create(&categoria).Error)
	return categoria
}

func crearProductoImportacion(t *testing.T, db *gorm.DB, producto Producto) Producto {
	t.Helper()
	inactivo := !producto.Estado
	require.NoError(t, db.Create(&producto).Error)
	// GORM omite el valor cero de campos con default (estado=true) al crear.
	if inactivo {
		require.NoError(t, db.Model(&Producto{}).Where("id = ?", producto.ID).Update("estado", false).Error)
		producto.Estado = false
	}
	return producto
}

func TestImportarInventario_PrevisualizarYCrearActualizar(t *testing.T) {
	db := testdb.NuevaBase(t, &Categoria{}, &Producto{})
	bebidas := crearCategoriaImportacion(t, db, "Bebidas")
	existente := crearProductoImportacion(t, db, Producto{
		Nombre:       "Bebida Original",
		Descripcion:  "Botella 1L",
		Stock:        10,
		StockMinimo:  3,
		Precio:       1500,
		Marca:        "MarcaX",
		CodigoBarras: "7800000000001",
		Unidad:       "unidades",
		Estado:       true,
		CategoriaID:  bebidas.ID,
	})

	csv := "codigo_barras;nombre;descripcion;categoria;marca;precio;stock;stock_minimo;unidad;estado\r\n" +
		"7800000000001;Bebida Actualizada;Nueva descripción;Bebidas;MarcaY;1.990;25;4;unidades;Activo\r\n" +
		"7800000000002;Producto Nuevo A;;Aseo;Marca A;2.500;7;2;unidades;Activo\r\n" +
		"7800000000003;Producto Nuevo B;;aseo;;3.000;0;;;Inactivo\r\n"
	archivo, err := ParsearCSVInventario([]byte(csv))
	require.NoError(t, err)

	opciones := OpcionesImportacion{ActualizarExistentes: true, SumarStock: false}
	preview, err := PlanificarImportacion(db, archivo, opciones)
	require.NoError(t, err)
	assert.Equal(t, ResumenImportacion{Total: 3, Crear: 2, Actualizar: 1, Omitir: 0, Errores: 0, CategoriasNuevas: 1}, preview.Resumen)
	assert.Equal(t, []string{"Aseo"}, preview.CategoriasNuevas)
	require.Len(t, preview.Filas, 3)
	assert.Equal(t, AccionActualizar, preview.Filas[0].Accion)
	require.NotNil(t, preview.Filas[0].StockResultante)
	assert.Equal(t, 25, *preview.Filas[0].StockResultante)
	assert.Equal(t, AccionCrear, preview.Filas[1].Accion)
	require.NotNil(t, preview.Filas[1].StockResultante)
	assert.Equal(t, 7, *preview.Filas[1].StockResultante)
	assert.Equal(t, AccionCrear, preview.Filas[2].Accion)
	assert.Equal(t, "Aseo", preview.Filas[2].Categoria, "la categoría nueva debe conservar su primera grafía")
	assert.Equal(t, "Inactivo", preview.Filas[2].Estado)

	// La vista previa no debe modificar la base de datos.
	var totalProductos, totalCategorias int64
	require.NoError(t, db.Model(&Producto{}).Count(&totalProductos).Error)
	require.NoError(t, db.Model(&Categoria{}).Count(&totalCategorias).Error)
	assert.Equal(t, int64(1), totalProductos)
	assert.Equal(t, int64(1), totalCategorias)
	var sinCambios Producto
	require.NoError(t, db.First(&sinCambios, "id = ?", existente.ID).Error)
	assert.Equal(t, 10, sinCambios.Stock)
	assert.Equal(t, "Bebida Original", sinCambios.Nombre)

	resultado, err := EjecutarImportacion(db, archivo, opciones)
	require.NoError(t, err)
	assert.Equal(t, preview.Resumen, resultado.Resumen)

	var actualizado Producto
	require.NoError(t, db.Preload("Categoria").First(&actualizado, "id = ?", existente.ID).Error)
	assert.Equal(t, "Bebida Actualizada", actualizado.Nombre)
	assert.Equal(t, "Nueva descripción", actualizado.Descripcion)
	assert.Equal(t, "MarcaY", actualizado.Marca)
	assert.Equal(t, 1990.0, actualizado.Precio)
	assert.Equal(t, 25, actualizado.Stock)
	assert.Equal(t, 4, actualizado.StockMinimo)
	assert.Equal(t, "unidades", actualizado.Unidad)
	assert.True(t, actualizado.Estado)
	assert.Equal(t, bebidas.ID, actualizado.CategoriaID)

	var nuevoA Producto
	require.NoError(t, db.Preload("Categoria").First(&nuevoA, "codigo_barras = ?", "7800000000002").Error)
	assert.Equal(t, "Producto Nuevo A", nuevoA.Nombre)
	assert.Equal(t, 7, nuevoA.Stock)
	assert.Equal(t, 2, nuevoA.StockMinimo)
	assert.Equal(t, 2500.0, nuevoA.Precio)
	assert.Equal(t, "Marca A", nuevoA.Marca)
	assert.Equal(t, "unidades", nuevoA.Unidad)
	assert.True(t, nuevoA.Estado)
	assert.Equal(t, "Aseo", nuevoA.Categoria.NombreCategoria)

	var nuevoB Producto
	require.NoError(t, db.Preload("Categoria").First(&nuevoB, "codigo_barras = ?", "7800000000003").Error)
	assert.Equal(t, "Producto Nuevo B", nuevoB.Nombre)
	assert.Equal(t, 0, nuevoB.Stock)
	assert.Equal(t, 5, nuevoB.StockMinimo, "stock mínimo por defecto para productos nuevos")
	assert.Equal(t, "unidades", nuevoB.Unidad, "unidad por defecto para productos nuevos")
	assert.False(t, nuevoB.Estado, "un producto creado como inactivo debe quedar inactivo")
	assert.Equal(t, "Aseo", nuevoB.Categoria.NombreCategoria)

	require.NoError(t, db.Model(&Categoria{}).Count(&totalCategorias).Error)
	assert.Equal(t, int64(2), totalCategorias, "solo debe crearse una categoría nueva aunque cambie la capitalización")
	activos, err := ObtenerTodosProductos(db)
	require.NoError(t, err)
	assert.Len(t, activos, 2)

	// Un producto inactivo existente se puede reactivar por código de barras.
	csvReactivar := "codigo_barras;nombre;precio;estado\r\n7800000000003;Producto Nuevo B;3.000;Activo\r\n"
	archivoReactivar, err := ParsearCSVInventario([]byte(csvReactivar))
	require.NoError(t, err)
	resultadoReactivar, err := EjecutarImportacion(db, archivoReactivar, opciones)
	require.NoError(t, err)
	assert.Equal(t, 1, resultadoReactivar.Resumen.Actualizar)
	require.NoError(t, db.Preload("Categoria").First(&nuevoB, "codigo_barras = ?", "7800000000003").Error)
	assert.True(t, nuevoB.Estado)
	assert.Equal(t, "Aseo", nuevoB.Categoria.NombreCategoria, "los campos opcionales vacíos conservan el valor previo")
	assert.Equal(t, 0, nuevoB.Stock)
	assert.Equal(t, 5, nuevoB.StockMinimo)
	activos, err = ObtenerTodosProductos(db)
	require.NoError(t, err)
	assert.Len(t, activos, 3)
}

func TestImportarInventario_OmitirExistentes(t *testing.T) {
	db := testdb.NuevaBase(t, &Categoria{}, &Producto{})
	bebidas := crearCategoriaImportacion(t, db, "Bebidas")
	existente := crearProductoImportacion(t, db, Producto{
		Nombre:       "Original",
		Descripcion:  "Sin tocar",
		Stock:        10,
		StockMinimo:  3,
		Precio:       1000,
		Marca:        "MarcaX",
		CodigoBarras: "7800000000001",
		Unidad:       "unidades",
		Estado:       true,
		CategoriaID:  bebidas.ID,
	})

	csv := "codigo_barras;nombre;precio;stock;categoria\r\n" +
		"7800000000001;Nombre Que No Aplica;9999;99;Otra\r\n" +
		"7800000000002;Nuevo;1500;4;Snacks\r\n"
	archivo, err := ParsearCSVInventario([]byte(csv))
	require.NoError(t, err)

	opciones := OpcionesImportacion{ActualizarExistentes: false, SumarStock: true}
	preview, err := PlanificarImportacion(db, archivo, opciones)
	require.NoError(t, err)
	assert.Equal(t, ResumenImportacion{Total: 2, Crear: 1, Actualizar: 0, Omitir: 1, Errores: 0, CategoriasNuevas: 1}, preview.Resumen)
	assert.Equal(t, []string{"Snacks"}, preview.CategoriasNuevas)
	assert.Equal(t, AccionOmitir, preview.Filas[0].Accion)
	assert.Equal(t, "Original", preview.Filas[0].Nombre)
	assert.Equal(t, "Bebidas", preview.Filas[0].Categoria)
	require.NotNil(t, preview.Filas[0].StockResultante)
	assert.Equal(t, 10, *preview.Filas[0].StockResultante)
	assert.Equal(t, AccionCrear, preview.Filas[1].Accion)

	resultado, err := EjecutarImportacion(db, archivo, opciones)
	require.NoError(t, err)
	assert.Equal(t, preview.Resumen, resultado.Resumen)

	var actual Producto
	require.NoError(t, db.First(&actual, "id = ?", existente.ID).Error)
	assert.Equal(t, "Original", actual.Nombre)
	assert.Equal(t, 10, actual.Stock)
	assert.Equal(t, 1000.0, actual.Precio)
	assert.Equal(t, bebidas.ID, actual.CategoriaID)

	var nuevo Producto
	require.NoError(t, db.Preload("Categoria").First(&nuevo, "codigo_barras = ?", "7800000000002").Error)
	assert.Equal(t, 4, nuevo.Stock)
	assert.Equal(t, "Snacks", nuevo.Categoria.NombreCategoria)

	var totalCategorias int64
	require.NoError(t, db.Model(&Categoria{}).Count(&totalCategorias).Error)
	assert.Equal(t, int64(2), totalCategorias, "no debe crearse la categoría de una fila omitida")
	var categoriasOtra int64
	require.NoError(t, db.Model(&Categoria{}).Where("nombre_categoria = ?", "Otra").Count(&categoriasOtra).Error)
	assert.Equal(t, int64(0), categoriasOtra)
}

func TestImportarInventario_SumarStockYConservarOpcionales(t *testing.T) {
	db := testdb.NuevaBase(t, &Categoria{}, &Producto{})
	bebidas := crearCategoriaImportacion(t, db, "Bebidas")
	existente := crearProductoImportacion(t, db, Producto{
		Nombre:       "Original",
		Descripcion:  "Original desc",
		Stock:        10,
		StockMinimo:  3,
		Precio:       1000,
		Marca:        "MarcaX",
		CodigoBarras: "7800000000001",
		Unidad:       "unidades",
		Estado:       true,
		CategoriaID:  bebidas.ID,
	})

	csv := "codigo_barras;nombre;precio;stock\r\n7800000000001;Renombrado;2.000;5\r\n"
	archivo, err := ParsearCSVInventario([]byte(csv))
	require.NoError(t, err)

	opciones := OpcionesImportacion{ActualizarExistentes: true, SumarStock: true}
	preview, err := PlanificarImportacion(db, archivo, opciones)
	require.NoError(t, err)
	assert.Equal(t, 0, preview.Resumen.CategoriasNuevas)
	assert.Empty(t, preview.CategoriasNuevas)
	require.NotNil(t, preview.Filas[0].StockResultante)
	assert.Equal(t, 15, *preview.Filas[0].StockResultante)
	assert.Equal(t, "Bebidas", preview.Filas[0].Categoria)

	resultado, err := EjecutarImportacion(db, archivo, opciones)
	require.NoError(t, err)
	assert.Equal(t, 1, resultado.Resumen.Actualizar)

	var actualizado Producto
	require.NoError(t, db.Preload("Categoria").First(&actualizado, "id = ?", existente.ID).Error)
	assert.Equal(t, "Renombrado", actualizado.Nombre)
	assert.Equal(t, 2000.0, actualizado.Precio)
	assert.Equal(t, 15, actualizado.Stock)
	assert.Equal(t, "Original desc", actualizado.Descripcion)
	assert.Equal(t, "MarcaX", actualizado.Marca)
	assert.Equal(t, 3, actualizado.StockMinimo)
	assert.Equal(t, "unidades", actualizado.Unidad)
	assert.Equal(t, "Bebidas", actualizado.Categoria.NombreCategoria)

	var totalCategorias int64
	require.NoError(t, db.Model(&Categoria{}).Count(&totalCategorias).Error)
	assert.Equal(t, int64(1), totalCategorias)

	// Producto nuevo sin columnas opcionales: usa los valores por defecto y la
	// categoría «Sin categoría».
	csvMinimo := "codigo_barras;nombre;precio\r\n7800000000009;Sin Categoria;1.000\r\n"
	archivoMinimo, err := ParsearCSVInventario([]byte(csvMinimo))
	require.NoError(t, err)
	previewMinimo, err := PlanificarImportacion(db, archivoMinimo, opciones)
	require.NoError(t, err)
	assert.Equal(t, []string{categoriaPorDefecto}, previewMinimo.CategoriasNuevas)
	require.NotNil(t, previewMinimo.Filas[0].StockResultante)
	assert.Equal(t, 0, *previewMinimo.Filas[0].StockResultante)
	assert.Equal(t, categoriaPorDefecto, previewMinimo.Filas[0].Categoria)

	_, err = EjecutarImportacion(db, archivoMinimo, opciones)
	require.NoError(t, err)
	var minimo Producto
	require.NoError(t, db.Preload("Categoria").First(&minimo, "codigo_barras = ?", "7800000000009").Error)
	assert.Equal(t, 0, minimo.Stock)
	assert.Equal(t, stockMinimoPorDefecto, minimo.StockMinimo)
	assert.Equal(t, unidadPorDefecto, minimo.Unidad)
	assert.True(t, minimo.Estado)
	assert.Equal(t, categoriaPorDefecto, minimo.Categoria.NombreCategoria)
}

func TestImportarInventario_ErroresBloqueanTodo(t *testing.T) {
	db := testdb.NuevaBase(t, &Categoria{}, &Producto{})
	bebidas := crearCategoriaImportacion(t, db, "Bebidas")
	existente := crearProductoImportacion(t, db, Producto{
		Nombre:       "Original",
		Descripcion:  "Original desc",
		Stock:        10,
		StockMinimo:  3,
		Precio:       1000,
		Marca:        "MarcaX",
		CodigoBarras: "7800000000001",
		Unidad:       "unidades",
		Estado:       true,
		CategoriaID:  bebidas.ID,
	})

	csv := "codigo_barras;nombre;precio;stock;categoria\r\n" +
		"7800000000001;Cambiado;2000;99;Bebidas\r\n" +
		"7800000000002;Nuevo Valido;1500;5;Nueva\r\n" +
		"7800000000003;Precio Malo;abc;5;Nueva\r\n" +
		"7800000000003;Duplicado;1200;5;Nueva\r\n"
	archivo, err := ParsearCSVInventario([]byte(csv))
	require.NoError(t, err)

	opciones := OpcionesImportacion{ActualizarExistentes: true}
	preview, err := PlanificarImportacion(db, archivo, opciones)
	require.NoError(t, err)
	assert.Equal(t, 2, preview.Resumen.Errores)
	assert.Equal(t, 1, preview.Resumen.Crear)
	assert.Equal(t, 1, preview.Resumen.Actualizar)
	assert.Equal(t, AccionError, preview.Filas[2].Accion)
	assert.Equal(t, AccionError, preview.Filas[3].Accion)
	assert.Contains(t, preview.Filas[3].Errores[0], "duplicado en el archivo")
	assert.Contains(t, preview.Filas[3].Errores[0], "fila 4")

	resultado, err := EjecutarImportacion(db, archivo, opciones)
	require.Error(t, err)
	var conErrores *ErrorImportacionConErrores
	require.True(t, errors.As(err, &conErrores))
	assert.Equal(t, 2, conErrores.Resultado.Resumen.Errores)
	require.NotNil(t, resultado)
	assert.Equal(t, 4, len(resultado.Filas))
	assert.ErrorContains(t, err, "2 filas con errores")

	var actual Producto
	require.NoError(t, db.First(&actual, "id = ?", existente.ID).Error)
	assert.Equal(t, "Original", actual.Nombre)
	assert.Equal(t, 10, actual.Stock)
	var totalProductos, totalCategorias int64
	require.NoError(t, db.Model(&Producto{}).Count(&totalProductos).Error)
	require.NoError(t, db.Model(&Categoria{}).Count(&totalCategorias).Error)
	assert.Equal(t, int64(1), totalProductos)
	assert.Equal(t, int64(1), totalCategorias, "no deben quedar categorías creadas tras el rollback")

	// Más de un producto en la base con el mismo código: la fila se marca como error.
	dbDuplicados := testdb.NuevaBase(t, &Categoria{}, &Producto{})
	catDuplicados := crearCategoriaImportacion(t, dbDuplicados, "Bebidas")
	for i := 0; i < 2; i++ {
		crearProductoImportacion(t, dbDuplicados, Producto{
			Nombre:       "Duplicado en BD",
			Precio:       1000,
			CodigoBarras: "7800000000100",
			Unidad:       "unidades",
			Estado:       true,
			CategoriaID:  catDuplicados.ID,
		})
	}
	archivoDuplicado, err := ParsearCSVInventario([]byte("codigo_barras;nombre;precio\r\n7800000000100;Duplicado;1000\r\n"))
	require.NoError(t, err)
	previewDuplicado, err := PlanificarImportacion(dbDuplicados, archivoDuplicado, opciones)
	require.NoError(t, err)
	assert.Equal(t, 1, previewDuplicado.Resumen.Errores)
	assert.Contains(t, previewDuplicado.Filas[0].Errores[0], "más de un producto registrado")
	_, err = EjecutarImportacion(dbDuplicados, archivoDuplicado, opciones)
	require.Error(t, err)

	// Desbordamiento al sumar stock: error de fila y sin cambios.
	dbDesborde := testdb.NuevaBase(t, &Categoria{}, &Producto{})
	catDesborde := crearCategoriaImportacion(t, dbDesborde, "Bebidas")
	crearProductoImportacion(t, dbDesborde, Producto{
		Nombre:       "Casi lleno",
		Stock:        10,
		Precio:       1000,
		CodigoBarras: "7800000000200",
		Unidad:       "unidades",
		Estado:       true,
		CategoriaID:  catDesborde.ID,
	})
	archivoDesborde, err := ParsearCSVInventario([]byte("codigo_barras;nombre;precio;stock\r\n7800000000200;Casi lleno;1000;1000000000\r\n"))
	require.NoError(t, err)
	previewDesborde, err := PlanificarImportacion(dbDesborde, archivoDesborde, OpcionesImportacion{ActualizarExistentes: true, SumarStock: true})
	require.NoError(t, err)
	assert.Equal(t, 1, previewDesborde.Resumen.Errores)
	assert.Contains(t, previewDesborde.Filas[0].Errores[0], "supera el máximo permitido")
	_, err = EjecutarImportacion(dbDesborde, archivoDesborde, OpcionesImportacion{ActualizarExistentes: true, SumarStock: true})
	require.Error(t, err)
	var sinTocar Producto
	require.NoError(t, dbDesborde.First(&sinTocar, "codigo_barras = ?", "7800000000200").Error)
	assert.Equal(t, 10, sinTocar.Stock)
}
