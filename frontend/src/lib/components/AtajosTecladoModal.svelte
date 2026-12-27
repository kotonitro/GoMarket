<script lang="ts">
	import { onMount } from 'svelte';
	import { Keyboard, X } from '@lucide/svelte';
	import { MODULOS_NAVEGACION } from '$lib/atajos';

	let {
		onClose,
		esAdmin = false
	}: {
		onClose: () => void;
		esAdmin?: boolean;
	} = $props();

	let modalRaiz: HTMLDivElement | undefined = $state();
	let dialogo: HTMLDivElement | undefined = $state();
	let botonCerrar: HTMLButtonElement | undefined = $state();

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

	type Atajo = {
		teclas: string[];
		separador?: 'o' | 'luego';
		descripcion: string;
	};

	const atajosGlobales: Atajo[] = [
		{ teclas: ['?'], descripcion: 'Abrir o cerrar esta ayuda de atajos' },
		{
			teclas: ['Esc'],
			descripcion: 'Cerrar esta ayuda, menús abiertos o ventanas de Ventas'
		}
	];

	const modulosNavegacion = $derived(
		MODULOS_NAVEGACION.filter((modulo) => !modulo.soloAdmin || esAdmin)
	);

	const atajosVentas: Atajo[] = [
		{ teclas: ['M'], descripcion: 'Abrir el ingreso manual de código de barras' },
		{ teclas: ['E'], descripcion: 'Elegir Efectivo y enfocar el monto recibido' },
		{ teclas: ['T'], descripcion: 'Elegir Tarjeta' },
		{ teclas: ['F'], descripcion: 'Elegir Fiado y enfocar la selección de cliente' },
		{
			teclas: ['+', '-'],
			separador: 'o',
			descripcion: 'Aumentar o disminuir la cantidad del último producto agregado'
		},
		{ teclas: ['Supr'], descripcion: 'Quitar del carrito el último producto agregado' },
		{
			teclas: ['C', 'Ctrl+Enter'],
			separador: 'o',
			descripcion: 'Confirmar la venta y cobrar'
		}
	];

	const atajosHistorial: Atajo[] = [
		{ teclas: ['/'], descripcion: 'Buscar venta por folio, vendedor o método de pago' }
	];

	onMount(() => {
		const activoPrevio =
			document.activeElement instanceof HTMLElement ? document.activeElement : null;
		const overflowPrevio = document.body.style.overflow;
		document.body.style.overflow = 'hidden';
		const restaurarFondo = modalRaiz ? aislarFondo(modalRaiz) : () => {};
		botonCerrar?.focus();
		return () => {
			restaurarFondo();
			document.body.style.overflow = overflowPrevio;
			if (activoPrevio && activoPrevio !== document.body && document.contains(activoPrevio)) {
				activoPrevio.focus();
			}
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

	function manejarTecla(e: KeyboardEvent) {
		if (e.key === 'Escape' || (e.key === '?' && !e.ctrlKey && !e.altKey && !e.metaKey)) {
			e.preventDefault();
			e.stopImmediatePropagation();
			onClose();
			return;
		}
		if (e.key === 'Tab') {
			atraparTabulacion(e);
		}
	}
</script>

<svelte:window onkeydown={manejarTecla} />

{#snippet tecla(texto: string)}
	<kbd
		class="inline-flex min-h-[1.6rem] min-w-[1.6rem] items-center justify-center rounded-md border border-border-color bg-bg-secondary px-1.5 py-0.5 font-sans text-[11px] font-bold leading-none text-text-primary shadow-[inset_0_-1px_0_rgba(0,0,0,0.08)]"
		>{texto}</kbd
	>
{/snippet}

{#snippet filasAtajos(atajos: Atajo[])}
	<ul class="flex flex-col divide-y divide-border-color rounded-xl border border-border-color">
		{#each atajos as atajo}
			<li class="flex items-center justify-between gap-4 px-4 py-2.5 text-sm">
				<span class="text-text-secondary">{atajo.descripcion}</span>
				<span class="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
					{#each atajo.teclas as teclaAtajo, i}
						{#if i > 0 && atajo.separador}
							<span class="text-[11px] text-text-muted">{atajo.separador}</span>
						{/if}
						{@render tecla(teclaAtajo)}
					{/each}
				</span>
			</li>
		{/each}
	</ul>
{/snippet}

<div
	bind:this={modalRaiz}
	data-atajos-teclado
	class="fixed inset-0 z-[200] flex items-center justify-center p-4 animate-modal-enter"
>
	<button
		type="button"
		class="absolute inset-0 h-full w-full cursor-default bg-black/60 backdrop-blur-[4px]"
		onclick={onClose}
		tabindex="-1"
		aria-label="Cerrar ventana"
	></button>
	<div
		bind:this={dialogo}
		class="relative flex max-h-[90vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-border-color bg-bg-card shadow-2xl"
		role="dialog"
		aria-modal="true"
		aria-labelledby="atajos-titulo"
		aria-describedby="atajos-descripcion"
		tabindex="-1"
	>
		<header class="flex items-start justify-between gap-4 border-b border-border-color px-6 py-4">
			<div class="flex items-start gap-3">
				<div
					class="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-primario/10 text-primario"
				>
					<Keyboard size={18} />
				</div>
				<div>
					<h2 id="atajos-titulo" class="text-base font-bold text-text-primary">
						Atajos de teclado
					</h2>
					<p id="atajos-descripcion" class="mt-0.5 text-xs text-text-secondary">
						Opera GoMarket sin mouse. Los atajos de una letra se desactivan mientras escribes en un
						campo.
					</p>
				</div>
			</div>
			<button
				bind:this={botonCerrar}
				type="button"
				class="rounded-lg p-1 text-text-muted hover:bg-border-color hover:text-text-primary"
				onclick={onClose}
				aria-label="Cerrar"
			>
				<X size={20} />
			</button>
		</header>

		<div class="flex flex-1 flex-col gap-6 overflow-y-auto px-6 py-5">
			<section aria-labelledby="atajos-generales-titulo">
				<h3
					id="atajos-generales-titulo"
					class="mb-2 text-xs font-bold uppercase tracking-wider text-text-muted"
				>
					Generales
				</h3>
				{@render filasAtajos(atajosGlobales)}
			</section>

			<section aria-labelledby="atajos-navegacion-titulo">
				<h3
					id="atajos-navegacion-titulo"
					class="mb-1 text-xs font-bold uppercase tracking-wider text-text-muted"
				>
					Navegación entre módulos
				</h3>
				<p class="mb-2 text-xs text-text-secondary">
					Presiona <strong class="font-semibold text-text-primary">G</strong> y luego el número del módulo:
				</p>
				<ul class="grid grid-cols-1 gap-2 sm:grid-cols-2">
					{#each modulosNavegacion as modulo}
						<li
							class="flex items-center justify-between gap-3 rounded-lg border border-border-color px-3 py-2 text-sm"
						>
							<span class="text-text-secondary">{modulo.nombre}</span>
							<span class="flex items-center gap-1.5">
								{@render tecla('G')}
								<span class="text-[11px] text-text-muted">luego</span>
								{@render tecla(modulo.tecla)}
							</span>
						</li>
					{/each}
				</ul>
			</section>

			<section aria-labelledby="atajos-ventas-titulo">
				<h3
					id="atajos-ventas-titulo"
					class="mb-2 text-xs font-bold uppercase tracking-wider text-text-muted"
				>
					Ventas → Registrar venta
				</h3>
				{@render filasAtajos(atajosVentas)}
				<p class="mt-2 text-xs text-text-muted">
					Con Efectivo seleccionado también puedes escribir el monto recibido y presionar
					<strong class="font-semibold text-text-secondary">Enter</strong>; con Fiado, elige el
					cliente y usa <strong class="font-semibold text-text-secondary">Ctrl+Enter</strong>.
				</p>
			</section>

			<section aria-labelledby="atajos-historial-titulo">
				<h3
					id="atajos-historial-titulo"
					class="mb-2 text-xs font-bold uppercase tracking-wider text-text-muted"
				>
					Ventas → Historial
				</h3>
				{@render filasAtajos(atajosHistorial)}
			</section>

			<p
				class="rounded-xl border border-border-color bg-bg-secondary/60 px-4 py-3 text-xs text-text-secondary"
			>
				El lector de código de barras sigue funcionando sin hacer clic: los atajos de una letra no
				interfieren con los códigos numéricos.
			</p>
		</div>

		<footer class="flex justify-end border-t border-border-color bg-text-primary/2 px-6 py-4">
			<button
				type="button"
				class="inline-flex cursor-pointer items-center justify-center rounded-lg border border-border-color bg-bg-secondary px-5 py-2.5 text-sm font-semibold text-text-primary hover:bg-text-primary/5"
				onclick={onClose}
			>
				Cerrar
			</button>
		</footer>
	</div>
</div>
