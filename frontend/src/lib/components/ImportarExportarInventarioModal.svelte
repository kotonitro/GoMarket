<script lang="ts">
	import { onMount, tick } from 'svelte';
	import {
		apiInventario,
		type AccionImportacion,
		type FormatoExportacion,
		type OpcionesImportacion,
		type ResultadoImportacion
	} from '$lib/api';
	import { toast } from '$lib/toastStore.svelte';
	import {
		ArrowDownUp,
		CircleAlert,
		CircleCheck,
		Download,
		FileSpreadsheet,
		FileText,
		Info,
		LoaderCircle,
		TriangleAlert,
		Upload,
		X
	} from '@lucide/svelte';

	let {
		onClose,
		onImported,
		origenFoco = null
	}: {
		onClose: () => void;
		onImported: () => void | Promise<void>;
		origenFoco?: HTMLElement | null;
	} = $props();

	const MAX_BYTES = 5 * 1024 * 1024;
	const LIMITE_FILAS_VISIBLES = 200;

	const COLUMNAS = [
		{
			nombre: 'codigo_barras',
			obligatoria: true,
			detalle: '13 dígitos EAN-13. También acepta UPC-A de 12 dígitos y le agrega un 0 inicial.'
		},
		{
			nombre: 'nombre',
			obligatoria: true,
			detalle: 'Nombre del producto (hasta 200 caracteres).'
		},
		{
			nombre: 'precio',
			obligatoria: true,
			detalle:
				'Precio de venta mayor a cero. Acepta coma o punto decimal, separadores de miles y símbolo $.'
		},
		{
			nombre: 'descripcion',
			obligatoria: false,
			detalle: 'Detalle opcional (hasta 1000 caracteres).'
		},
		{
			nombre: 'categoria',
			obligatoria: false,
			detalle: 'Si no existe, se crea automáticamente. Por defecto: «Sin categoría».'
		},
		{ nombre: 'marca', obligatoria: false, detalle: 'Marca o fabricante (hasta 100 caracteres).' },
		{
			nombre: 'stock',
			obligatoria: false,
			detalle: 'Stock actual entero mayor o igual a 0. En productos nuevos, por defecto 0.'
		},
		{
			nombre: 'stock_minimo',
			obligatoria: false,
			detalle: 'Alerta de stock mínimo. En productos nuevos, por defecto 5.'
		},
		{
			nombre: 'unidad',
			obligatoria: false,
			detalle: 'Unidad de venta, por ejemplo unidades o kg. Por defecto: unidades.'
		},
		{
			nombre: 'estado',
			obligatoria: false,
			detalle: 'Activo o Inactivo. Por defecto: Activo en productos nuevos.'
		}
	];

	const formatoPrecio = new Intl.NumberFormat('es-CL', {
		style: 'currency',
		currency: 'CLP',
		minimumFractionDigits: 0,
		maximumFractionDigits: 2
	});

	let pestana = $state<'importar' | 'exportar'>('importar');
	let archivo = $state<File | null>(null);
	let arrastrando = $state(false);
	let modalRaiz: HTMLDivElement | undefined = $state();
	let dialogo: HTMLDivElement | undefined = $state();
	let inputArchivo: HTMLInputElement | undefined = $state();
	let botonCerrar: HTMLButtonElement | undefined = $state();
	let botonDropzone: HTMLButtonElement | undefined = $state();
	let botonAccion: HTMLButtonElement | undefined = $state();
	let botonPlantilla: HTMLButtonElement | undefined = $state();
	let botonExportarExcel: HTMLButtonElement | undefined = $state();
	let botonExportarEstandar: HTMLButtonElement | undefined = $state();
	let tabImportar: HTMLButtonElement | undefined = $state();
	let tabExportar: HTMLButtonElement | undefined = $state();
	let zonaResultado: HTMLDivElement | undefined = $state();
	let actualizarExistentes = $state(true);
	let sumarStock = $state(false);
	let analizando = $state(false);
	let importando = $state(false);
	let descargando = $state<FormatoExportacion | 'plantilla' | null>(null);
	let errorArchivo = $state('');
	let errorGeneral = $state('');
	let resultado = $state<ResultadoImportacion | null>(null);
	let mostrarTodas = $state(false);
	let anuncio = $state('');
	let anuncioId = 0;

	const ocupado = $derived(analizando || importando);
	const totalACambiar = $derived(
		resultado ? resultado.resumen.crear + resultado.resumen.actualizar : 0
	);
	const puedeImportar = $derived(
		!!resultado && resultado.resumen.errores === 0 && totalACambiar > 0 && !!archivo && !ocupado
	);
	const filasVisibles = $derived(
		resultado
			? mostrarTodas
				? resultado.filas
				: resultado.filas.slice(0, LIMITE_FILAS_VISIBLES)
			: []
	);
	const textoBotonImportar = $derived.by(() => {
		if (!resultado) return 'Analizar archivo';
		const { crear, actualizar, errores } = resultado.resumen;
		if (errores > 0) return 'Corrige los errores para importar';
		if (crear === 0 && actualizar === 0) return 'Nada por importar';
		if (crear > 0 && actualizar === 0) {
			return `Importar ${crear} ${crear === 1 ? 'producto nuevo' : 'productos nuevos'}`;
		}
		if (actualizar > 0 && crear === 0) {
			return `Actualizar ${actualizar} ${actualizar === 1 ? 'producto' : 'productos'}`;
		}
		return `Importar ${crear + actualizar} cambios`;
	});

	const SELECTOR_ENFOCABLES = [
		'a[href]',
		'button:not([disabled])',
		'input:not([disabled]):not([type="hidden"])',
		'select:not([disabled])',
		'textarea:not([disabled])',
		'summary',
		'[tabindex]:not([tabindex="-1"])'
	].join(',');

	type CambioFondo = {
		elemento: HTMLElement;
		teniaInert: boolean;
		ariaHiddenPrevio: string | null;
	};

	onMount(() => {
		const activoPrevio =
			origenFoco ?? (document.activeElement instanceof HTMLElement ? document.activeElement : null);
		const overflowPrevio = document.body.style.overflow;
		document.body.style.overflow = 'hidden';
		const restaurarFondo = modalRaiz ? aislarFondo(modalRaiz) : () => {};
		botonCerrar?.focus();
		return () => {
			restaurarFondo();
			document.body.style.overflow = overflowPrevio;
			if (activoPrevio && document.contains(activoPrevio)) activoPrevio.focus();
		};
	});

	function aislarFondo(raiz: HTMLElement): () => void {
		const cambios: CambioFondo[] = [];
		let actual: HTMLElement | null = raiz;
		while (actual && actual !== document.body && actual.parentElement) {
			const padre: HTMLElement = actual.parentElement;
			for (const hermano of Array.from(padre.children)) {
				if (hermano === actual || !(hermano instanceof HTMLElement)) continue;
				const teniaInert = hermano.hasAttribute('inert');
				const ariaHiddenPrevio = hermano.getAttribute('aria-hidden');
				hermano.setAttribute('inert', '');
				hermano.setAttribute('aria-hidden', 'true');
				cambios.push({ elemento: hermano, teniaInert, ariaHiddenPrevio });
			}
			actual = padre;
		}
		return () => {
			for (const cambio of cambios.reverse()) {
				if (!cambio.teniaInert) cambio.elemento.removeAttribute('inert');
				if (cambio.ariaHiddenPrevio === null) {
					cambio.elemento.removeAttribute('aria-hidden');
				} else {
					cambio.elemento.setAttribute('aria-hidden', cambio.ariaHiddenPrevio);
				}
			}
		};
	}

	function esVisible(elemento: HTMLElement): boolean {
		if (elemento.hidden || elemento.closest('[hidden], [inert]')) return false;
		const estilo = window.getComputedStyle(elemento);
		if (estilo.display === 'none' || estilo.visibility === 'hidden') return false;
		return elemento.getClientRects().length > 0;
	}

	function enfocablesDelDialogo(): HTMLElement[] {
		if (!dialogo) return [];
		return Array.from(dialogo.querySelectorAll<HTMLElement>(SELECTOR_ENFOCABLES)).filter(
			(elemento) => elemento.tabIndex >= 0 && esVisible(elemento)
		);
	}

	function atraparTabulacion(e: KeyboardEvent) {
		if (!dialogo) return;
		const enfocables = enfocablesDelDialogo();
		if (enfocables.length === 0) {
			e.preventDefault();
			dialogo.focus();
			return;
		}
		const primero = enfocables[0];
		const ultimo = enfocables[enfocables.length - 1];
		const activo = document.activeElement instanceof HTMLElement ? document.activeElement : null;
		if (!activo || !dialogo.contains(activo) || !enfocables.includes(activo)) {
			e.preventDefault();
			(e.shiftKey ? ultimo : primero).focus();
			return;
		}
		if (e.shiftKey && activo === primero) {
			e.preventDefault();
			ultimo.focus();
		} else if (!e.shiftKey && activo === ultimo) {
			e.preventDefault();
			primero.focus();
		}
	}

	function opcionesActuales(): OpcionesImportacion {
		return {
			actualizar_existentes: actualizarExistentes,
			sumar_stock: actualizarExistentes && sumarStock
		};
	}

	function solicitarCierre() {
		if (ocupado || descargando !== null) return;
		onClose();
	}

	function manejarTecla(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			if (!ocupado && descargando === null) {
				e.preventDefault();
				onClose();
			}
			return;
		}
		if (e.key === 'Tab') {
			atraparTabulacion(e);
		}
	}

	function manejarTeclaPestanas(e: KeyboardEvent) {
		if (ocupado || descargando !== null) return;
		let destino: 'importar' | 'exportar' | null = null;
		if (e.key === 'ArrowRight') {
			destino = pestana === 'importar' ? 'exportar' : 'importar';
		} else if (e.key === 'ArrowLeft') {
			destino = pestana === 'exportar' ? 'importar' : 'exportar';
		} else if (e.key === 'Home') {
			destino = 'importar';
		} else if (e.key === 'End') {
			destino = 'exportar';
		}
		if (!destino) return;
		e.preventDefault();
		if (destino !== pestana) cambiarPestana(destino);
		(destino === 'importar' ? tabImportar : tabExportar)?.focus();
	}

	async function anunciar(mensaje: string) {
		const id = ++anuncioId;
		anuncio = '';
		await tick();
		if (id !== anuncioId) return;
		anuncio = mensaje;
	}

	function textoResumen(resultadoActual: ResultadoImportacion): string {
		const resumen = resultadoActual.resumen;
		const partes = [
			`${resumen.total} ${resumen.total === 1 ? 'fila' : 'filas'}`,
			`${resumen.crear} por crear`,
			`${resumen.actualizar} por actualizar`,
			`${resumen.omitir} ${resumen.omitir === 1 ? 'omitida' : 'omitidas'}`,
			`${resumen.errores} ${resumen.errores === 1 ? 'con error' : 'con errores'}`
		];
		if (resultadoActual.categorias_nuevas.length > 0) {
			const total = resultadoActual.categorias_nuevas.length;
			partes.push(`${total} ${total === 1 ? 'categoría nueva' : 'categorías nuevas'}`);
		}
		return `Vista previa lista: ${partes.join(', ')}.`;
	}

	async function enfocarAccionPrincipal() {
		await tick();
		if (botonAccion && !botonAccion.disabled) botonAccion.focus();
		else if (zonaResultado) zonaResultado.focus();
	}

	async function enfocarDropzone() {
		await tick();
		if (botonDropzone && !botonDropzone.disabled) botonDropzone.focus();
	}

	function cambiarPestana(nueva: 'importar' | 'exportar') {
		if (ocupado || descargando !== null || pestana === nueva) return;
		pestana = nueva;
		errorGeneral = '';
		errorArchivo = '';
		anuncio = '';
	}

	function invalidarAnalisis() {
		resultado = null;
		mostrarTodas = false;
		errorGeneral = '';
		anuncio = '';
	}

	function formatearTamano(bytes: number): string {
		if (bytes < 1024) return `${bytes} B`;
		if (bytes < 1024 * 1024) {
			return `${(bytes / 1024).toFixed(1).replace('.', ',')} KB`;
		}
		return `${(bytes / (1024 * 1024)).toFixed(1).replace('.', ',')} MB`;
	}

	function formatearPrecio(precio: number): string {
		return Number.isFinite(precio) ? formatoPrecio.format(precio) : '$0';
	}

	function etiquetaAccion(accion: AccionImportacion): string {
		switch (accion) {
			case 'crear':
				return 'Crear';
			case 'actualizar':
				return 'Actualizar';
			case 'omitir':
				return 'Omitir';
			default:
				return 'Error';
		}
	}

	function clasesAccion(accion: AccionImportacion): string {
		switch (accion) {
			case 'crear':
				return 'border-green-500/20 bg-green-500/10 text-green-600 dark:text-green-400';
			case 'actualizar':
				return 'border-blue-500/20 bg-blue-500/10 text-blue-600 dark:text-blue-400';
			case 'omitir':
				return 'border-border-color bg-bg-primary text-text-muted';
			default:
				return 'border-red-500/20 bg-red-500/10 text-red-600 dark:text-red-400';
		}
	}

	function abrirSelectorArchivo() {
		if (ocupado || !inputArchivo) return;
		inputArchivo.value = '';
		inputArchivo.click();
	}

	function seleccionarArchivo(file: File) {
		errorArchivo = '';
		const nombre = file.name.toLowerCase();

		if (nombre.endsWith('.xlsx') || nombre.endsWith('.xls')) {
			errorArchivo =
				'Los archivos de Excel (.xlsx / .xls) no se pueden leer directamente. Ábrelo en Excel, guárdalo como «CSV UTF-8 (delimitado por comas)» y vuelve a intentarlo.';
			if (inputArchivo) inputArchivo.value = '';
			return;
		}

		const extensionValida =
			nombre.endsWith('.csv') || nombre.endsWith('.txt') || nombre.endsWith('.tsv');
		const tipoTexto = file.type.startsWith('text/') || file.type === 'application/vnd.ms-excel';
		if (!extensionValida && !tipoTexto) {
			errorArchivo = 'Selecciona un archivo CSV (.csv) o de texto delimitado (.txt, .tsv).';
			if (inputArchivo) inputArchivo.value = '';
			return;
		}
		if (file.size === 0) {
			errorArchivo = 'El archivo está vacío.';
			if (inputArchivo) inputArchivo.value = '';
			return;
		}
		if (file.size > MAX_BYTES) {
			errorArchivo = 'El archivo supera el tamaño máximo permitido (5 MB).';
			if (inputArchivo) inputArchivo.value = '';
			return;
		}
		errorGeneral = '';
		resultado = null;
		mostrarTodas = false;
		archivo = file;
		void enfocarAccionPrincipal();
	}

	function manejarSeleccionArchivo(e: Event) {
		const file = (e.currentTarget as HTMLInputElement).files?.[0];
		if (file) seleccionarArchivo(file);
	}

	function quitarArchivo() {
		if (ocupado) return;
		archivo = null;
		resultado = null;
		mostrarTodas = false;
		errorArchivo = '';
		errorGeneral = '';
		if (inputArchivo) inputArchivo.value = '';
		void enfocarDropzone();
	}

	function manejarDragOver(e: DragEvent) {
		e.preventDefault();
		if (ocupado) return;
		arrastrando = true;
		if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy';
	}

	function manejarDragLeave(e: DragEvent) {
		const destino = e.relatedTarget as Node | null;
		if (destino && (e.currentTarget as HTMLElement).contains(destino)) return;
		arrastrando = false;
	}

	function manejarDrop(e: DragEvent) {
		e.preventDefault();
		arrastrando = false;
		if (ocupado) return;
		const file = e.dataTransfer?.files?.[0];
		if (file) seleccionarArchivo(file);
	}

	function manejarCambioActualizar(e: Event) {
		actualizarExistentes = (e.currentTarget as HTMLInputElement).checked;
		if (!actualizarExistentes) sumarStock = false;
		invalidarAnalisis();
	}

	function manejarCambioSumar(e: Event) {
		sumarStock = (e.currentTarget as HTMLInputElement).checked;
		invalidarAnalisis();
	}

	async function analizarArchivo() {
		if (!archivo || ocupado) return;
		analizando = true;
		errorGeneral = '';
		resultado = null;
		mostrarTodas = false;
		void anunciar('Analizando archivo…');
		let enfocarResumen = false;
		try {
			resultado = await apiInventario.previsualizar(archivo, opcionesActuales());
			const resumen = resultado.resumen;
			enfocarResumen = resumen.errores > 0 || resumen.crear + resumen.actualizar === 0;
			void anunciar(textoResumen(resultado));
		} catch (err: any) {
			errorGeneral = err?.message || 'No se pudo analizar el archivo.';
			anuncio = '';
		} finally {
			analizando = false;
			await tick();
			if (resultado) {
				if (enfocarResumen || !botonAccion || botonAccion.disabled) zonaResultado?.focus();
				else botonAccion.focus();
			} else if (botonAccion && !botonAccion.disabled) {
				botonAccion.focus();
			}
		}
	}

	async function confirmarImportacion() {
		if (!archivo || !puedeImportar) return;
		importando = true;
		errorGeneral = '';
		void anunciar('Importando inventario…');
		let respuesta: ResultadoImportacion;
		try {
			respuesta = await apiInventario.importar(archivo, opcionesActuales());
		} catch (err: any) {
			if (Array.isArray(err?.filas) && err?.resumen) {
				resultado = {
					resumen: err.resumen,
					columnas: err.columnas ?? { detectadas: {}, ignoradas: [] },
					categorias_nuevas: err.categorias_nuevas ?? [],
					filas: err.filas
				};
				void anunciar(textoResumen(resultado));
			} else {
				anuncio = '';
			}
			errorGeneral = err?.message || 'No se pudo completar la importación.';
			importando = false;
			await tick();
			if (botonAccion && !botonAccion.disabled) botonAccion.focus();
			else zonaResultado?.focus();
			return;
		}
		const { crear, actualizar, omitir } = respuesta.resumen;
		const partes: string[] = [];
		if (crear > 0) partes.push(`${crear} ${crear === 1 ? 'creado' : 'creados'}`);
		if (actualizar > 0) {
			partes.push(`${actualizar} ${actualizar === 1 ? 'actualizado' : 'actualizados'}`);
		}
		if (omitir > 0) partes.push(`${omitir} ${omitir === 1 ? 'omitido' : 'omitidos'}`);
		toast.show(`Inventario importado: ${partes.join(', ') || 'sin cambios'}.`, 'success');
		try {
			await onImported();
		} finally {
			onClose();
		}
	}

	function descargarBlob(blob: Blob, nombreArchivo: string) {
		const url = URL.createObjectURL(blob);
		const enlace = document.createElement('a');
		enlace.href = url;
		enlace.download = nombreArchivo;
		document.body.appendChild(enlace);
		enlace.click();
		enlace.remove();
		setTimeout(() => URL.revokeObjectURL(url), 1000);
	}

	async function exportar(formato: FormatoExportacion) {
		if (descargando !== null || ocupado) return;
		descargando = formato;
		errorGeneral = '';
		void anunciar(formato === 'excel' ? 'Generando CSV para Excel…' : 'Generando CSV estándar…');
		try {
			const { blob, nombreArchivo } = await apiInventario.exportar(formato);
			descargarBlob(blob, nombreArchivo);
			toast.show('Inventario exportado correctamente.', 'success');
			void anunciar('Inventario exportado correctamente.');
		} catch (err: any) {
			errorGeneral = err?.message || 'No se pudo exportar el inventario.';
			anuncio = '';
		} finally {
			descargando = null;
			await tick();
			const boton = formato === 'excel' ? botonExportarExcel : botonExportarEstandar;
			if (boton && !boton.disabled) boton.focus();
		}
	}

	async function descargarPlantilla() {
		if (descargando !== null || ocupado) return;
		descargando = 'plantilla';
		errorGeneral = '';
		void anunciar('Generando plantilla…');
		try {
			const { blob, nombreArchivo } = await apiInventario.plantilla();
			descargarBlob(blob, nombreArchivo);
			toast.show('Plantilla descargada.', 'success');
			void anunciar('Plantilla descargada.');
		} catch (err: any) {
			errorGeneral = err?.message || 'No se pudo descargar la plantilla.';
			anuncio = '';
		} finally {
			descargando = null;
			await tick();
			if (botonPlantilla && !botonPlantilla.disabled) botonPlantilla.focus();
		}
	}
</script>

<svelte:window onkeydown={manejarTecla} />

<div
	bind:this={modalRaiz}
	class="fixed inset-0 z-50 flex items-center justify-center p-4 animate-modal-enter"
>
	<button
		type="button"
		class="absolute inset-0 h-full w-full cursor-default bg-text-primary/40 backdrop-blur-[4px]"
		onclick={solicitarCierre}
		tabindex="-1"
		aria-label="Cerrar ventana"
	></button>
	<div
		bind:this={dialogo}
		class="relative flex max-h-[90vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-border-color bg-bg-card shadow-2xl"
		role="dialog"
		aria-modal="true"
		aria-labelledby="intercambio-inventario-titulo"
		aria-describedby="intercambio-inventario-descripcion"
		aria-busy={ocupado || descargando !== null}
		tabindex="-1"
	>
		<div class="sr-only" role="status" aria-live="polite" aria-atomic="true">{anuncio}</div>
		<header class="flex items-start justify-between gap-4 border-b border-border-color px-6 py-4">
			<div class="flex items-center gap-3">
				<div
					class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-primario/10 text-primario"
				>
					<ArrowDownUp size={20} />
				</div>
				<div>
					<h3 id="intercambio-inventario-titulo" class="text-lg font-bold text-text-primary">
						Importar y exportar inventario
					</h3>
					<p id="intercambio-inventario-descripcion" class="text-xs text-text-muted">
						Compatible con archivos CSV de Excel y de otros sistemas POS
					</p>
				</div>
			</div>
			<button
				bind:this={botonCerrar}
				type="button"
				class="rounded-lg p-1 text-text-muted hover:bg-border-color hover:text-text-primary disabled:cursor-not-allowed disabled:opacity-50"
				onclick={solicitarCierre}
				disabled={ocupado || descargando !== null}
				aria-label="Cerrar"
			>
				<X size={20} />
			</button>
		</header>

		<div class="flex border-b border-border-color px-6" role="tablist" aria-label="Secciones">
			<button
				bind:this={tabImportar}
				type="button"
				role="tab"
				id="tab-importar"
				aria-selected={pestana === 'importar'}
				aria-controls="panel-importar"
				tabindex={pestana === 'importar' ? 0 : -1}
				class="flex items-center gap-2 border-b-2 px-4 py-3 text-sm font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-60 {pestana ===
				'importar'
					? 'border-primario text-primario'
					: 'border-transparent text-text-muted hover:text-text-primary'}"
				onclick={() => cambiarPestana('importar')}
				onkeydown={manejarTeclaPestanas}
				disabled={ocupado || descargando !== null}
			>
				<Upload size={16} />
				Importar
			</button>
			<button
				bind:this={tabExportar}
				type="button"
				role="tab"
				id="tab-exportar"
				aria-selected={pestana === 'exportar'}
				aria-controls="panel-exportar"
				tabindex={pestana === 'exportar' ? 0 : -1}
				class="flex items-center gap-2 border-b-2 px-4 py-3 text-sm font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-60 {pestana ===
				'exportar'
					? 'border-primario text-primario'
					: 'border-transparent text-text-muted hover:text-text-primary'}"
				onclick={() => cambiarPestana('exportar')}
				onkeydown={manejarTeclaPestanas}
				disabled={ocupado || descargando !== null}
			>
				<Download size={16} />
				Exportar
			</button>
		</div>

		<div class="flex-1 overflow-y-auto p-6">
			{#if errorGeneral}
				<div
					class="mb-5 flex items-start gap-3 rounded-lg border border-red-500/15 bg-danger-bg p-4 text-sm text-danger-color"
					role="alert"
				>
					<CircleAlert size={18} class="mt-0.5 shrink-0" />
					<span>{errorGeneral}</span>
				</div>
			{/if}

			{#if pestana === 'importar'}
				<div
					id="panel-importar"
					role="tabpanel"
					aria-labelledby="tab-importar"
					class="flex flex-col gap-5"
				>
					<div
						class="rounded-xl border border-border-color bg-bg-primary/60 p-4 text-sm text-text-secondary"
					>
						<div class="flex items-start gap-3">
							<Info size={18} class="mt-0.5 shrink-0 text-primario" />
							<div class="flex flex-col gap-1">
								<p>
									Sube un CSV con tu inventario en formato GoMarket o de otro POS. Se aceptan
									separadores <code>;</code>, <code>,</code> o tabulador, codificación UTF-8, UTF-16
									o Windows-1252 y encabezados habituales en español e inglés (por ejemplo
									<em>Código</em>, <em>Producto</em>, <em>Valor</em>, <em>Existencia</em>).
								</p>
								<p class="text-xs text-text-muted">
									Columnas obligatorias: código de barras, nombre y precio. Primero verás una vista
									previa y confirmarás antes de guardar nada.
								</p>
							</div>
						</div>
					</div>

					<input
						bind:this={inputArchivo}
						type="file"
						accept=".csv,.txt,.tsv,text/csv,text/plain,text/tab-separated-values,application/vnd.ms-excel"
						class="hidden"
						onchange={manejarSeleccionArchivo}
						disabled={ocupado}
					/>

					{#if !archivo}
						<button
							bind:this={botonDropzone}
							type="button"
							class="flex w-full flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed px-6 py-8 text-center transition-colors disabled:cursor-not-allowed disabled:opacity-60 {arrastrando
								? 'border-primario bg-primario/5'
								: 'border-border-color-hover bg-bg-primary hover:border-primario hover:bg-primario/5'}"
							onclick={abrirSelectorArchivo}
							ondragover={manejarDragOver}
							ondragleave={manejarDragLeave}
							ondrop={manejarDrop}
							disabled={ocupado}
						>
							<span
								class="flex h-11 w-11 items-center justify-center rounded-full bg-primario/10 text-primario"
							>
								<Upload size={20} />
							</span>
							<span class="text-sm font-semibold text-text-primary">
								{arrastrando
									? 'Suelta el archivo aquí'
									: 'Selecciona un archivo CSV o arrástralo aquí'}
							</span>
							<span class="text-xs text-text-muted">
								Máximo 5 MB y 5000 productos · formatos .csv, .txt o .tsv
							</span>
						</button>
					{:else}
						<div
							class="flex flex-col gap-3 rounded-xl border border-border-color bg-bg-primary px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
						>
							<div class="flex min-w-0 items-center gap-3">
								<div
									class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-primario/10 text-primario"
								>
									<FileSpreadsheet size={20} />
								</div>
								<div class="min-w-0">
									<p class="truncate text-sm font-semibold text-text-primary" title={archivo.name}>
										{archivo.name}
									</p>
									<p class="text-xs text-text-muted">{formatearTamano(archivo.size)} · CSV</p>
								</div>
							</div>
							<div class="flex shrink-0 items-center gap-2">
								<button
									type="button"
									class="rounded-lg border border-border-color bg-bg-card px-3 py-1.5 text-xs font-semibold text-text-primary hover:bg-bg-secondary disabled:cursor-not-allowed disabled:opacity-50"
									onclick={abrirSelectorArchivo}
									disabled={ocupado}
								>
									Cambiar archivo
								</button>
								<button
									type="button"
									class="rounded-lg px-3 py-1.5 text-xs font-semibold text-text-muted hover:text-danger-color disabled:cursor-not-allowed disabled:opacity-50"
									onclick={quitarArchivo}
									disabled={ocupado}
								>
									Quitar
								</button>
							</div>
						</div>
					{/if}

					{#if errorArchivo}
						<div
							class="flex items-start gap-3 rounded-lg border border-red-500/15 bg-danger-bg p-4 text-sm text-danger-color"
							role="alert"
						>
							<CircleAlert size={18} class="mt-0.5 shrink-0" />
							<span>{errorArchivo}</span>
						</div>
					{/if}

					<div class="flex flex-wrap items-center justify-between gap-2">
						<p class="text-xs text-text-muted">
							¿Aún no tienes archivo? Descarga la plantilla con las columnas esperadas.
						</p>
						<button
							bind:this={botonPlantilla}
							type="button"
							class="inline-flex items-center gap-1.5 text-xs font-semibold text-primario hover:text-primario-hover disabled:cursor-not-allowed disabled:opacity-50"
							onclick={descargarPlantilla}
							disabled={descargando !== null || ocupado}
						>
							{#if descargando === 'plantilla'}
								<LoaderCircle size={14} class="animate-spin" />
								Generando...
							{:else}
								<Download size={14} />
							{/if}
							Descargar plantilla CSV
						</button>
					</div>

					<fieldset class="flex flex-col gap-3 rounded-xl border border-border-color p-4">
						<legend class="px-1 text-xs font-semibold uppercase tracking-wide text-text-muted">
							Opciones de importación
						</legend>
						<label class="flex cursor-pointer items-start gap-3">
							<input
								type="checkbox"
								class="mt-0.5 h-4 w-4 rounded border-border-color text-primario focus:ring-primario"
								checked={actualizarExistentes}
								onchange={manejarCambioActualizar}
								disabled={ocupado}
							/>
							<span class="flex flex-col">
								<span class="text-sm font-semibold text-text-primary">
									Actualizar productos existentes
								</span>
								<span class="text-xs text-text-muted">
									Busca por código de barras. Si lo desactivas, los productos ya registrados se
									omitirán sin cambios.
								</span>
							</span>
						</label>
						<label
							class="flex items-start gap-3 {actualizarExistentes
								? 'cursor-pointer'
								: 'cursor-not-allowed opacity-60'}"
						>
							<input
								type="checkbox"
								class="mt-0.5 h-4 w-4 rounded border-border-color text-primario focus:ring-primario"
								checked={sumarStock}
								onchange={manejarCambioSumar}
								disabled={ocupado || !actualizarExistentes}
							/>
							<span class="flex flex-col">
								<span class="text-sm font-semibold text-text-primary">
									Sumar stock a productos existentes
								</span>
								<span class="text-xs text-text-muted">
									{#if sumarStock && actualizarExistentes}
										El stock del archivo se suma al stock actual. Los productos nuevos usan el stock
										del archivo.
									{:else}
										El stock del archivo reemplaza al stock actual del producto existente.
									{/if}
								</span>
							</span>
						</label>
					</fieldset>

					{#if resultado}
						{@const resumen = resultado.resumen}
						<div
							bind:this={zonaResultado}
							class="flex flex-col gap-4 rounded-xl"
							role="region"
							aria-label="Vista previa de la importación"
							tabindex="-1"
						>
							<div class="grid grid-cols-2 gap-3 sm:grid-cols-5">
								<div class="rounded-xl border border-border-color bg-bg-primary px-3 py-2.5">
									<p class="text-[0.68rem] font-semibold uppercase tracking-wide text-text-muted">
										Filas
									</p>
									<p class="text-lg font-bold text-text-primary">{resumen.total}</p>
								</div>
								<div class="rounded-xl border border-border-color bg-bg-primary px-3 py-2.5">
									<p class="text-[0.68rem] font-semibold uppercase tracking-wide text-text-muted">
										Crear
									</p>
									<p class="text-lg font-bold text-green-600 dark:text-green-400">
										{resumen.crear}
									</p>
								</div>
								<div class="rounded-xl border border-border-color bg-bg-primary px-3 py-2.5">
									<p class="text-[0.68rem] font-semibold uppercase tracking-wide text-text-muted">
										Actualizar
									</p>
									<p class="text-lg font-bold text-blue-600 dark:text-blue-400">
										{resumen.actualizar}
									</p>
								</div>
								<div class="rounded-xl border border-border-color bg-bg-primary px-3 py-2.5">
									<p class="text-[0.68rem] font-semibold uppercase tracking-wide text-text-muted">
										Omitir
									</p>
									<p class="text-lg font-bold text-text-secondary">{resumen.omitir}</p>
								</div>
								<div class="rounded-xl border border-border-color bg-bg-primary px-3 py-2.5">
									<p class="text-[0.68rem] font-semibold uppercase tracking-wide text-text-muted">
										Errores
									</p>
									<p
										class="text-lg font-bold {resumen.errores > 0
											? 'text-red-600 dark:text-red-400'
											: 'text-text-muted'}"
									>
										{resumen.errores}
									</p>
								</div>
							</div>

							{#if resumen.errores > 0}
								<div
									class="flex items-start gap-3 rounded-lg border border-red-500/15 bg-danger-bg p-4 text-sm text-danger-color"
									role="alert"
								>
									<TriangleAlert size={18} class="mt-0.5 shrink-0" />
									<span>
										Hay {resumen.errores}
										{resumen.errores === 1 ? 'fila' : 'filas'} con errores. Corrige el archivo y vuelve
										a analizarlo; no se guardará ningún cambio.
									</span>
								</div>
							{:else if totalACambiar === 0}
								<div
									class="flex items-start gap-3 rounded-lg border border-border-color bg-bg-primary p-4 text-sm text-text-secondary"
									role="status"
								>
									<Info size={18} class="mt-0.5 shrink-0 text-primario" />
									<span>
										{actualizarExistentes
											? 'No hay productos nuevos ni cambios por aplicar.'
											: 'Todos los productos del archivo ya existen y la actualización está desactivada. No hay cambios por aplicar.'}
									</span>
								</div>
							{:else}
								<div
									class="flex items-start gap-3 rounded-lg border border-border-color bg-bg-primary p-4 text-sm text-text-secondary"
									role="status"
								>
									<CircleCheck size={18} class="mt-0.5 shrink-0 text-exito" />
									<span>Vista previa lista. Todavía no se ha modificado el inventario.</span>
								</div>
							{/if}

							{#if resultado.categorias_nuevas.length > 0}
								<div class="flex flex-wrap items-center gap-2 text-sm">
									<span class="text-xs font-semibold uppercase tracking-wide text-text-muted">
										Categorías nuevas:
									</span>
									{#each resultado.categorias_nuevas as nombre (nombre)}
										<span
											class="rounded-full border border-accent-light/40 bg-accent-light/10 px-3 py-1 text-xs font-bold text-accent"
										>
											{nombre}
										</span>
									{/each}
								</div>
							{/if}

							<details
								class="rounded-xl border border-border-color bg-bg-primary/60 px-4 py-3 text-sm text-text-secondary"
							>
								<summary
									class="cursor-pointer text-xs font-semibold text-text-secondary hover:text-text-primary"
								>
									Columnas detectadas ({Object.keys(resultado.columnas.detectadas).length})
									{#if resultado.columnas.ignoradas.length > 0}
										· {resultado.columnas.ignoradas.length} ignorada{resultado.columnas.ignoradas
											.length === 1
											? ''
											: 's'}
									{/if}
								</summary>
								<div class="mt-3 flex flex-col gap-2">
									<div class="flex flex-wrap gap-1.5">
										{#each Object.entries(resultado.columnas.detectadas) as [campo, encabezado] (campo)}
											<span
												class="inline-flex items-center gap-1 rounded-md border border-border-color bg-bg-card px-2 py-1 text-xs"
											>
												<span class="font-semibold text-text-primary">{encabezado}</span>
												<span class="text-text-muted">→ {campo}</span>
											</span>
										{/each}
									</div>
									{#if resultado.columnas.ignoradas.length > 0}
										<p class="text-xs text-text-muted">
											Columnas ignoradas: {resultado.columnas.ignoradas.join(', ')}
										</p>
									{/if}
								</div>
							</details>

							<div class="overflow-hidden rounded-xl border border-border-color">
								<div class="overflow-x-auto">
									<table class="w-full min-w-[840px] text-left text-sm text-text-primary">
										<thead
											class="border-b border-border-color bg-bg-primary/60 text-xs uppercase tracking-wide text-text-muted"
										>
											<tr>
												<th class="px-3 py-3 font-semibold">Fila</th>
												<th class="px-3 py-3 font-semibold">Acción</th>
												<th class="px-3 py-3 font-semibold">Código de barras</th>
												<th class="px-3 py-3 font-semibold">Producto</th>
												<th class="px-3 py-3 font-semibold">Categoría</th>
												<th class="px-3 py-3 text-right font-semibold">Precio</th>
												<th class="px-3 py-3 text-right font-semibold">Stock final</th>
												<th class="px-3 py-3 font-semibold">Estado</th>
											</tr>
										</thead>
										<tbody class="divide-y divide-border-color">
											{#each filasVisibles as fila (fila.fila)}
												<tr class="align-top {fila.accion === 'error' ? 'bg-danger-bg/40' : ''}">
													<td class="px-3 py-3 text-xs text-text-muted">{fila.fila}</td>
													<td class="px-3 py-3">
														<span
															class="inline-flex rounded-full border px-2.5 py-1 text-[0.7rem] font-bold {clasesAccion(
																fila.accion
															)}"
														>
															{etiquetaAccion(fila.accion)}
														</span>
													</td>
													<td
														class="whitespace-nowrap px-3 py-3 font-mono text-xs text-text-secondary"
													>
														{fila.codigo_barras || '—'}
													</td>
													<td class="px-3 py-3">
														<div class="flex max-w-[260px] flex-col gap-1">
															<span class="font-semibold text-text-primary"
																>{fila.nombre || '—'}</span
															>
															{#if fila.errores?.length}
																<ul class="flex flex-col gap-0.5 text-xs text-danger-color">
																	{#each fila.errores as mensaje (mensaje)}
																		<li>{mensaje}</li>
																	{/each}
																</ul>
															{/if}
															{#if fila.avisos?.length}
																<ul class="flex flex-col gap-0.5 text-xs text-accent">
																	{#each fila.avisos as mensaje (mensaje)}
																		<li>{mensaje}</li>
																	{/each}
																</ul>
															{/if}
														</div>
													</td>
													<td class="px-3 py-3 text-text-secondary">{fila.categoria || '—'}</td>
													<td
														class="whitespace-nowrap px-3 py-3 text-right font-semibold text-text-primary"
													>
														{formatearPrecio(fila.precio)}
													</td>
													<td class="whitespace-nowrap px-3 py-3 text-right">
														{#if fila.stock_resultante !== undefined}
															<span class="font-semibold text-text-primary"
																>{fila.stock_resultante}</span
															>
															{#if fila.stock_importado !== undefined && (fila.accion === 'crear' || fila.accion === 'actualizar')}
																<span class="block text-[0.7rem] text-text-muted">
																	archivo: {fila.stock_importado}
																</span>
															{/if}
														{:else}
															<span class="text-text-muted">—</span>
														{/if}
													</td>
													<td class="whitespace-nowrap px-3 py-3 text-xs text-text-secondary">
														{fila.estado || '—'}
													</td>
												</tr>
											{/each}
										</tbody>
									</table>
								</div>
							</div>

							{#if resultado.filas.length > LIMITE_FILAS_VISIBLES}
								<div
									class="flex flex-wrap items-center justify-between gap-2 text-xs text-text-muted"
								>
									<span>
										{#if mostrarTodas}
											Mostrando las {resultado.filas.length} filas.
										{:else}
											Mostrando las primeras {LIMITE_FILAS_VISIBLES} de {resultado.filas.length} filas.
										{/if}
									</span>
									<button
										type="button"
										class="font-semibold text-primario hover:text-primario-hover"
										onclick={() => (mostrarTodas = !mostrarTodas)}
									>
										{mostrarTodas
											? 'Mostrar solo las primeras'
											: `Mostrar todas (${resultado.filas.length})`}
									</button>
								</div>
							{/if}
						</div>
					{/if}
				</div>
			{:else}
				<div
					id="panel-exportar"
					role="tabpanel"
					aria-labelledby="tab-exportar"
					class="flex flex-col gap-5"
				>
					<div
						class="rounded-xl border border-border-color bg-bg-primary/60 p-4 text-sm text-text-secondary"
					>
						<div class="flex items-start gap-3">
							<Info size={18} class="mt-0.5 shrink-0 text-primario" />
							<p>
								Descarga todo tu inventario (productos activos e inactivos) en CSV para respaldarlo
								o migrarlo a otro sistema POS. El archivo incluye la categoría de cada producto, por
								lo que también puedes volver a importarlo en GoMarket sin perder datos.
							</p>
						</div>
					</div>

					<div class="grid grid-cols-1 gap-4 md:grid-cols-2">
						<div
							class="flex flex-col justify-between gap-4 rounded-xl border border-border-color bg-bg-primary p-4"
						>
							<div class="flex flex-col gap-2">
								<div class="flex items-center gap-2">
									<span
										class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-primario/10 text-primario"
									>
										<FileSpreadsheet size={18} />
									</span>
									<h4 class="text-sm font-bold text-text-primary">Formato Excel (recomendado)</h4>
								</div>
								<p class="text-xs leading-relaxed text-text-muted">
									Usa punto y coma (<code>;</code>) como separador, coma decimal y BOM UTF-8. Se
									abre directamente en Excel en español sin configurar nada.
								</p>
							</div>
							<button
								bind:this={botonExportarExcel}
								type="button"
								class="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-primario px-4 py-2.5 text-sm font-semibold text-white transition-transform hover:scale-[1.02] active:scale-95 disabled:cursor-not-allowed disabled:opacity-60"
								onclick={() => exportar('excel')}
								disabled={descargando !== null || ocupado}
							>
								{#if descargando === 'excel'}
									<LoaderCircle size={18} class="animate-spin" />
									Generando...
								{:else}
									<Download size={18} />
									Descargar CSV para Excel
								{/if}
							</button>
						</div>

						<div
							class="flex flex-col justify-between gap-4 rounded-xl border border-border-color bg-bg-primary p-4"
						>
							<div class="flex flex-col gap-2">
								<div class="flex items-center gap-2">
									<span
										class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-bg-secondary text-text-secondary"
									>
										<FileText size={18} />
									</span>
									<h4 class="text-sm font-bold text-text-primary">Formato estándar</h4>
								</div>
								<p class="text-xs leading-relaxed text-text-muted">
									Usa coma (<code>,</code>) como separador y punto decimal, sin BOM. Ideal para
									importar en otros sistemas POS o procesar con herramientas.
								</p>
							</div>
							<button
								bind:this={botonExportarEstandar}
								type="button"
								class="inline-flex w-full items-center justify-center gap-2 rounded-xl border border-border-color bg-bg-card px-4 py-2.5 text-sm font-semibold text-text-primary hover:bg-bg-secondary disabled:cursor-not-allowed disabled:opacity-60"
								onclick={() => exportar('estandar')}
								disabled={descargando !== null || ocupado}
							>
								{#if descargando === 'estandar'}
									<LoaderCircle size={18} class="animate-spin" />
									Generando...
								{:else}
									<Download size={18} />
									Descargar CSV estándar
								{/if}
							</button>
						</div>
					</div>

					<div
						class="flex flex-col gap-3 rounded-xl border border-border-color bg-bg-primary p-4 sm:flex-row sm:items-center sm:justify-between"
					>
						<div class="flex items-start gap-3">
							<span
								class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-bg-secondary text-text-secondary"
							>
								<FileText size={18} />
							</span>
							<div>
								<h4 class="text-sm font-bold text-text-primary">Plantilla vacía</h4>
								<p class="text-xs text-text-muted">
									Solo con los encabezados canónicos, lista para completar tu inventario.
								</p>
							</div>
						</div>
						<button
							bind:this={botonPlantilla}
							type="button"
							class="inline-flex shrink-0 items-center justify-center gap-2 rounded-xl border border-border-color bg-bg-card px-4 py-2.5 text-sm font-semibold text-text-primary hover:bg-bg-secondary disabled:cursor-not-allowed disabled:opacity-60"
							onclick={descargarPlantilla}
							disabled={descargando !== null || ocupado}
						>
							{#if descargando === 'plantilla'}
								<LoaderCircle size={18} class="animate-spin" />
								Generando...
							{:else}
								<Download size={18} />
								Descargar plantilla
							{/if}
						</button>
					</div>

					<div class="rounded-xl border border-border-color">
						<div class="border-b border-border-color px-4 py-3">
							<h4 class="text-sm font-bold text-text-primary">Columnas del archivo</h4>
							<p class="text-xs text-text-muted">
								Solo las tres primeras son obligatorias al importar. Las demás son opcionales.
							</p>
						</div>
						<div class="overflow-x-auto">
							<table class="w-full min-w-[520px] text-left text-xs text-text-secondary">
								<thead
									class="border-b border-border-color bg-bg-primary/60 uppercase tracking-wide text-text-muted"
								>
									<tr>
										<th class="px-4 py-2.5 font-semibold">Columna</th>
										<th class="px-4 py-2.5 font-semibold">Obligatoria</th>
										<th class="px-4 py-2.5 font-semibold">Descripción</th>
									</tr>
								</thead>
								<tbody class="divide-y divide-border-color">
									{#each COLUMNAS as columna (columna.nombre)}
										<tr>
											<td class="whitespace-nowrap px-4 py-2.5 font-mono text-text-primary">
												{columna.nombre}
											</td>
											<td class="px-4 py-2.5">{columna.obligatoria ? 'Sí' : 'No'}</td>
											<td class="px-4 py-2.5">{columna.detalle}</td>
										</tr>
									{/each}
								</tbody>
							</table>
						</div>
					</div>
				</div>
			{/if}
		</div>

		{#if pestana === 'importar'}
			<footer
				class="flex flex-col-reverse gap-3 border-t border-border-color bg-text-primary/2 px-6 py-4 sm:flex-row sm:items-center sm:justify-between"
			>
				<p class="text-xs text-text-muted">
					{#if resultado}
						{#if resultado.resumen.errores > 0}
							Corrige los errores y vuelve a analizar el archivo.
						{:else if totalACambiar === 0}
							No hay productos nuevos ni cambios por aplicar.
						{:else}
							Se aplicarán {totalACambiar}
							{totalACambiar === 1 ? 'cambio' : 'cambios'} en una sola transacción.
						{/if}
					{:else if archivo}
						Analiza el archivo para ver la vista previa antes de importar.
					{:else}
						Selecciona un archivo CSV para comenzar.
					{/if}
				</p>
				<div class="flex justify-end gap-3">
					<button
						type="button"
						class="font-semibold text-text-muted hover:text-text-primary disabled:cursor-not-allowed disabled:opacity-50"
						onclick={solicitarCierre}
						disabled={ocupado || descargando !== null}
					>
						Cancelar
					</button>
					{#if !resultado}
						<button
							bind:this={botonAccion}
							type="button"
							class="inline-flex items-center justify-center gap-2 rounded-xl bg-primario px-6 py-2.5 text-sm font-semibold text-white transition-transform hover:scale-[1.02] active:scale-95 disabled:cursor-not-allowed disabled:opacity-60"
							onclick={analizarArchivo}
							disabled={!archivo || ocupado}
						>
							{#if analizando}
								<LoaderCircle size={18} class="animate-spin" />
								Analizando...
							{:else}
								{textoBotonImportar}
							{/if}
						</button>
					{:else}
						<button
							bind:this={botonAccion}
							type="button"
							class="inline-flex items-center justify-center gap-2 rounded-xl bg-primario px-6 py-2.5 text-sm font-semibold text-white transition-transform hover:scale-[1.02] active:scale-95 disabled:cursor-not-allowed disabled:opacity-60"
							onclick={confirmarImportacion}
							disabled={!puedeImportar}
						>
							{#if importando}
								<LoaderCircle size={18} class="animate-spin" />
								Importando...
							{:else}
								{textoBotonImportar}
							{/if}
						</button>
					{/if}
				</div>
			</footer>
		{:else}
			<footer class="flex justify-end border-t border-border-color bg-text-primary/2 px-6 py-4">
				<button
					type="button"
					class="inline-flex cursor-pointer items-center justify-center gap-2 rounded-lg border border-border-color bg-bg-secondary px-5 py-2.5 text-sm font-semibold text-text-primary hover:bg-text-primary/5 disabled:cursor-not-allowed disabled:opacity-50"
					onclick={solicitarCierre}
					disabled={ocupado || descargando !== null}
				>
					Cerrar
				</button>
			</footer>
		{/if}
	</div>
</div>
