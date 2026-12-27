package inventario

import (
	"sync"
	"testing"

	"backend/internal/testdb"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImportarInventario_ConcurrenteNoDuplicaCategoriasNiProductos(t *testing.T) {
	db := testdb.NuevaBase(t, &Categoria{}, &Producto{})

	archivoA, err := ParsearCSVInventario([]byte("codigo_barras;nombre;precio;stock;categoria\r\n7800000000011;Producto A;1000;5;Nueva Categoría\r\n"))
	require.NoError(t, err)
	archivoB, err := ParsearCSVInventario([]byte("codigo_barras;nombre;precio;stock;categoria\r\n7800000000011;Producto A;1000;5;Nueva Categoría\r\n7800000000012;Producto B;1500;3;nueva categoría\r\n"))
	require.NoError(t, err)

	opciones := OpcionesImportacion{ActualizarExistentes: true}
	var wg sync.WaitGroup
	errores := make([]error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, errores[0] = EjecutarImportacion(db, archivoA, opciones)
	}()
	go func() {
		defer wg.Done()
		_, errores[1] = EjecutarImportacion(db, archivoB, opciones)
	}()
	wg.Wait()

	require.NoError(t, errores[0])
	require.NoError(t, errores[1])

	var categorias int64
	require.NoError(t, db.Model(&Categoria{}).Count(&categorias).Error)
	assert.Equal(t, int64(1), categorias, "la categoría nueva no debe duplicarse")

	var productos int64
	require.NoError(t, db.Model(&Producto{}).Count(&productos).Error)
	assert.Equal(t, int64(2), productos)

	var repetidos int64
	require.NoError(t, db.Model(&Producto{}).Where("codigo_barras = ?", "7800000000011").Count(&repetidos).Error)
	assert.Equal(t, int64(1), repetidos, "el mismo código no debe quedar duplicado")
}
