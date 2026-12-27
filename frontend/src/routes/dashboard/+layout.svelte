<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';
	import { checkSession, logout, apiClientes } from '$lib/api';
	import { auth } from '$lib/authStore.svelte';
	import { toast } from '$lib/toastStore.svelte';
	import { MODULOS_NAVEGACION } from '$lib/atajos';
	import AtajosTecladoModal from '$lib/components/AtajosTecladoModal.svelte';
	import '../layout.css';
	import logo from '$lib/assets/logo.svg';
	import {
		LayoutDashboard,
		ShoppingCart,
		Package,
		Users,
		Tag,
		UserCog,
		LogOut,
		MonitorSmartphone,
		Sun,
		Moon,
		Bell,
		Shield,
		Menu,
		X,
		Keyboard
	} from '@lucide/svelte';

	let { children } = $props();

	let verificando = $state(true);
	let empleadoActual = $state<{
		nombre: string;
		usuario: string;
		rol: string;
		es_admin: boolean;
	} | null>(null);
	let isDark = $state(false);
	let isOnline = $state(true);

	function handleNetworkOnline() {
		isOnline = true;
	}

	function handleNetworkOffline() {
		isOnline = false;
	}

	function isModuleEnabled(href: string): boolean {
		if (isOnline) return true;
		return href.startsWith('/dashboard/ventas');
	}

	$effect(() => {
		if (!isOnline && !$page.url.pathname.startsWith('/dashboard/ventas')) {
			goto('/dashboard/ventas');
		}
	});

	let isNotificationsOpen = $state(false);
	let notificaciones = $state<any[]>([]);
	let loadingNotificaciones = $state(false);

	let currentDate = $state('');
	let isSidebarOpen = $state(false);
	let atajosAbiertos = $state(false);
	let gPendiente = false;
	let gTimer: number | undefined;

	function toggleSidebar() {
		isSidebarOpen = !isSidebarOpen;
	}

	function closeSidebar() {
		isSidebarOpen = false;
	}

	function abrirAtajos() {
		isNotificationsOpen = false;
		closeSidebar();
		cancelarNavegacionPendiente();
		atajosAbiertos = true;
	}

	function cerrarAtajos() {
		atajosAbiertos = false;
	}

	function cancelarNavegacionPendiente() {
		gPendiente = false;
		if (gTimer !== undefined) {
			window.clearTimeout(gTimer);
			gTimer = undefined;
		}
	}

	function iniciarNavegacionPendiente() {
		cancelarNavegacionPendiente();
		gPendiente = true;
		gTimer = window.setTimeout(() => {
			gPendiente = false;
			gTimer = undefined;
		}, 1500);
	}

	function esCampoEditable(target: EventTarget | null): boolean {
		if (!(target instanceof HTMLElement)) return false;
		return (
			target.tagName === 'INPUT' ||
			target.tagName === 'SELECT' ||
			target.tagName === 'TEXTAREA' ||
			target.isContentEditable ||
			target.closest('[contenteditable="true"]') !== null
		);
	}

	function hayDialogoAbierto(): boolean {
		return document.querySelector('[role="dialog"]') !== null;
	}

	function navegarModulo(tecla: string) {
		const modulo = MODULOS_NAVEGACION.find(
			(m) => m.tecla === tecla && (!m.soloAdmin || empleadoActual?.es_admin)
		);
		if (!modulo) return;
		if (!isModuleEnabled(modulo.href)) {
			toast.show('Solo el módulo de Ventas está disponible en modo offline.', 'error');
			return;
		}
		closeSidebar();
		isNotificationsOpen = false;
		goto(modulo.href);
	}

	function handleAtajosGlobales(e: KeyboardEvent) {
		if (verificando || atajosAbiertos) return;

		const dialogoAbierto = hayDialogoAbierto();
		if (!dialogoAbierto && e.key === 'Escape' && (isNotificationsOpen || isSidebarOpen)) {
			e.preventDefault();
			isNotificationsOpen = false;
			closeSidebar();
			cancelarNavegacionPendiente();
			return;
		}

		if (esCampoEditable(e.target) || dialogoAbierto) {
			cancelarNavegacionPendiente();
			return;
		}

		if (e.ctrlKey || e.altKey || e.metaKey || e.repeat) return;

		if (e.key === '?') {
			e.preventDefault();
			e.stopPropagation();
			abrirAtajos();
			return;
		}

		if (gPendiente) {
			if (/^[1-8]$/.test(e.key)) {
				e.preventDefault();
				e.stopPropagation();
				const tecla = e.key;
				cancelarNavegacionPendiente();
				navegarModulo(tecla);
				return;
			}
			if (e.key.toLowerCase() === 'g') {
				e.preventDefault();
				e.stopPropagation();
				iniciarNavegacionPendiente();
				return;
			}
			cancelarNavegacionPendiente();
		}

		if (e.key.toLowerCase() === 'g') {
			e.preventDefault();
			e.stopPropagation();
			iniciarNavegacionPendiente();
		}
	}

	let pageTitle = $derived.by(() => {
		const path = $page.url.pathname;
		if (path === '/dashboard') return 'Dashboard';
		if (path.startsWith('/dashboard/ventas')) return 'Ventas';
		if (path.startsWith('/dashboard/productos')) return 'Productos';
		if (path.startsWith('/dashboard/clientes')) return 'Clientes';
		if (path.startsWith('/dashboard/promociones')) return 'Promociones';
		if (path.startsWith('/dashboard/empleados')) return 'Empleados';
		if (path.startsWith('/dashboard/roles')) return 'Roles';
		if (path.startsWith('/dashboard/cajas')) return 'Cajas';
		return 'Dashboard';
	});

	onMount(async () => {
		try {
			if (typeof window !== 'undefined') {
				isOnline = navigator.onLine;
				window.addEventListener('online', handleNetworkOnline);
				window.addEventListener('offline', handleNetworkOffline);
				window.addEventListener('keydown', handleAtajosGlobales, true);

				const savedTheme = localStorage.getItem('theme');
				if (
					savedTheme === 'dark' ||
					(!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
				) {
					isDark = true;
					document.documentElement.classList.add('dark');
				}
			}

			currentDate = new Intl.DateTimeFormat('es-CL', {
				weekday: 'long',
				year: 'numeric',
				month: 'long',
				day: 'numeric'
			}).format(new Date());

			empleadoActual = await checkSession();
			auth.login(empleadoActual as any);

			try {
				const res = await apiClientes.getAll();
				const clientes = Array.isArray(res) ? res : [];
				notificaciones = clientes.filter(
					(c: any) => (c.fiado_actual || 0) >= (c.fiado_maximo || 20000)
				);
			} catch (e) {
				// Silenciamos errores de carga de notificaciones para no bloquear el layout
			}

			verificando = false;
		} catch (error) {
			goto('/login');
		}
	});

	onDestroy(() => {
		if (typeof window !== 'undefined') {
			window.removeEventListener('online', handleNetworkOnline);
			window.removeEventListener('offline', handleNetworkOffline);
			window.removeEventListener('keydown', handleAtajosGlobales, true);
			cancelarNavegacionPendiente();
		}
	});

	function toggleTheme() {
		isDark = !isDark;
		if (isDark) {
			document.documentElement.classList.add('dark');
			localStorage.setItem('theme', 'dark');
		} else {
			document.documentElement.classList.remove('dark');
			localStorage.setItem('theme', 'light');
		}
	}

	async function handleLogout() {
		try {
			await logout();
			auth.logout();
		} catch (error) {
			console.error('Error al intentar cerrar sesión:', error);
		} finally {
			goto('/login');
		}
	}

	async function toggleNotifications() {
		isNotificationsOpen = !isNotificationsOpen;
		if (isNotificationsOpen) {
			loadingNotificaciones = true;
			try {
				const res = await apiClientes.getAll();
				const clientes = Array.isArray(res) ? res : [];
				notificaciones = clientes.filter(
					(c: any) => (c.fiado_actual || 0) >= (c.fiado_maximo || 20000)
				);
			} catch (err) {
				console.error('Error fetching notifications:', err);
			} finally {
				loadingNotificaciones = false;
			}
		}
	}

	function isActive(path: string) {
		if (path === '/dashboard') {
			return $page.url.pathname === '/dashboard';
		}
		return $page.url.pathname.startsWith(path);
	}
</script>

{#if verificando}
	<div class="flex h-screen items-center justify-center text-xl text-primario">
		Verificando credenciales...
	</div>
{:else}
	<div class="flex h-screen w-screen overflow-hidden {isOnline ? '' : 'pt-10'}">
		{#if !isOnline}
			<div
				class="fixed left-0 right-0 top-0 z-[60] bg-danger-solid px-4 py-2 text-center text-sm font-semibold text-white shadow-md"
			>
				Modo Offline Activo: Las funciones de administración están deshabilitadas temporalmente
				hasta recuperar la conexión. Solo se permiten ventas
			</div>
		{/if}

		{#if isSidebarOpen}
			<div
				class="fixed inset-0 z-40 bg-black/50 md:hidden"
				onclick={closeSidebar}
				role="presentation"
			></div>
		{/if}

		<aside
			class="sidebar-scroll fixed md:static left-0 top-0 z-50 flex h-full w-[240px] shrink-0 -translate-x-full transform flex-col justify-between overflow-y-auto border-r border-sidebar-border bg-sidebar-bg px-5 py-6 text-sidebar-text transition-transform duration-300 ease-in-out {isSidebarOpen
				? 'translate-x-0'
				: '-translate-x-full'} md:translate-x-0"
		>
			<div class="flex flex-col gap-8">
				<div class="mb-[-1rem] flex justify-end md:hidden">
					<button
						onclick={closeSidebar}
						class="rounded-lg p-2 text-sidebar-text hover:bg-sidebar-hover hover:text-sidebar-strong"
						aria-label="Cerrar menú"
					>
						<X size={24} />
					</button>
				</div>

				<a
					href="/dashboard"
					class="flex items-center gap-3 px-2 transition-opacity hover:opacity-80 {isOnline
						? ''
						: 'pointer-events-none opacity-40 cursor-not-allowed'}"
					onclick={closeSidebar}
				>
					<img src={logo} alt="GoMarket" class="h-11 w-11 rounded-lg object-cover" />
					<div class="flex flex-col">
						<h2 class="text-lg font-semibold leading-tight text-white">GoMarket</h2>
						<p class="text-xs font-medium text-sidebar-icon">Gestión comercial</p>
					</div>
				</a>

				<nav class="flex flex-col gap-1">
					<span
						class="mb-1 mt-2 px-3 text-xs font-bold uppercase tracking-wider text-sidebar-heading"
					>
						Principal
					</span>

					<a
						href="/dashboard"
						class="relative flex items-center gap-3 rounded-xl border p-3 {isActive('/dashboard')
							? 'border-sidebar-active-border bg-sidebar-active text-sidebar-active-text'
							: 'border-transparent hover:bg-sidebar-hover hover:text-sidebar-strong'} {isModuleEnabled(
							'/dashboard'
						)
							? ''
							: 'pointer-events-none opacity-40 cursor-not-allowed'}"
						onclick={closeSidebar}
					>
						<LayoutDashboard size={20} />
						<span class="font-medium">Dashboard</span>
						{#if isActive('/dashboard')}
							<span class="absolute right-4 h-1.5 w-1.5 rounded-full bg-sidebar-icon"></span>
						{/if}
					</a>

					<a
						href="/dashboard/ventas"
						class="relative flex items-center gap-3 rounded-xl border p-3 {isActive(
							'/dashboard/ventas'
						)
							? 'border-sidebar-active-border bg-sidebar-active text-sidebar-active-text'
							: 'border-transparent hover:bg-sidebar-hover hover:text-sidebar-strong'} {isModuleEnabled(
							'/dashboard/ventas'
						)
							? ''
							: 'pointer-events-none opacity-40 cursor-not-allowed'}"
						onclick={closeSidebar}
					>
						<ShoppingCart size={20} />
						<span class="font-medium">Ventas</span>
						{#if isActive('/dashboard/ventas')}
							<span class="absolute right-4 h-1.5 w-1.5 rounded-full bg-sidebar-icon"></span>
						{/if}
					</a>

					<a
						href="/dashboard/productos"
						class="relative flex items-center gap-3 rounded-xl border p-3 {isActive(
							'/dashboard/productos'
						)
							? 'border-sidebar-active-border bg-sidebar-active text-sidebar-active-text'
							: 'border-transparent hover:bg-sidebar-hover hover:text-sidebar-strong'} {isModuleEnabled(
							'/dashboard/productos'
						)
							? ''
							: 'pointer-events-none opacity-40 cursor-not-allowed'}"
						onclick={closeSidebar}
					>
						<Package size={20} />
						<span class="font-medium">Productos</span>
						{#if isActive('/dashboard/productos')}
							<span class="absolute right-4 h-1.5 w-1.5 rounded-full bg-sidebar-icon"></span>
						{/if}
					</a>

					<a
						href="/dashboard/clientes"
						class="relative flex items-center gap-3 rounded-xl border p-3 {isActive(
							'/dashboard/clientes'
						)
							? 'border-sidebar-active-border bg-sidebar-active text-sidebar-active-text'
							: 'border-transparent hover:bg-sidebar-hover hover:text-sidebar-strong'} {isModuleEnabled(
							'/dashboard/clientes'
						)
							? ''
							: 'pointer-events-none opacity-40 cursor-not-allowed'}"
						onclick={closeSidebar}
					>
						<Users size={20} />
						<span class="font-medium">Clientes</span>
						{#if isActive('/dashboard/clientes')}
							<span class="absolute right-4 h-1.5 w-1.5 rounded-full bg-sidebar-icon"></span>
						{/if}
					</a>

					<a
						href="/dashboard/promociones"
						class="relative flex items-center gap-3 rounded-xl border p-3 {isActive(
							'/dashboard/promociones'
						)
							? 'border-sidebar-active-border bg-sidebar-active text-sidebar-active-text'
							: 'border-transparent hover:bg-sidebar-hover hover:text-sidebar-strong'} {isModuleEnabled(
							'/dashboard/promociones'
						)
							? ''
							: 'pointer-events-none opacity-40 cursor-not-allowed'}"
						onclick={closeSidebar}
					>
						<Tag size={20} />
						<span class="font-medium">Promociones</span>
						{#if isActive('/dashboard/promociones')}
							<span class="absolute right-4 h-1.5 w-1.5 rounded-full bg-sidebar-icon"></span>
						{/if}
					</a>

					{#if empleadoActual?.es_admin}
						<div class="mt-4 border-t border-sidebar-border pt-4">
							<span
								class="mb-2 block px-3 text-xs font-bold uppercase tracking-wider text-sidebar-heading"
							>
								Administración
							</span>
						</div>

						<a
							href="/dashboard/empleados"
							class="relative flex items-center gap-3 rounded-xl border p-3 {isActive(
								'/dashboard/empleados'
							)
								? 'border-sidebar-active-border bg-sidebar-active text-sidebar-active-text'
								: 'border-transparent hover:bg-sidebar-hover hover:text-sidebar-strong'} {isModuleEnabled(
								'/dashboard/empleados'
							)
								? ''
								: 'pointer-events-none opacity-40 cursor-not-allowed'}"
							onclick={closeSidebar}
						>
							<UserCog size={20} />
							<span class="font-medium">Empleados</span>
							{#if isActive('/dashboard/empleados')}
								<span class="absolute right-4 h-1.5 w-1.5 rounded-full bg-sidebar-icon"></span>
							{/if}
						</a>

						<a
							href="/dashboard/roles"
							class="relative flex items-center gap-3 rounded-xl border p-3 {isActive(
								'/dashboard/roles'
							)
								? 'border-sidebar-active-border bg-sidebar-active text-sidebar-active-text'
								: 'border-transparent hover:bg-sidebar-hover hover:text-sidebar-strong'} {isModuleEnabled(
								'/dashboard/roles'
							)
								? ''
								: 'pointer-events-none opacity-40 cursor-not-allowed'}"
							onclick={closeSidebar}
						>
							<Shield size={20} />
							<span class="font-medium">Roles</span>
							{#if isActive('/dashboard/roles')}
								<span class="absolute right-4 h-1.5 w-1.5 rounded-full bg-sidebar-icon"></span>
							{/if}
						</a>

						<a
							href="/dashboard/cajas"
							class="relative flex items-center gap-3 rounded-xl border p-3 {isActive(
								'/dashboard/cajas'
							)
								? 'border-sidebar-active-border bg-sidebar-active text-sidebar-active-text'
								: 'border-transparent hover:bg-sidebar-hover hover:text-sidebar-strong'} {isModuleEnabled(
								'/dashboard/cajas'
							)
								? ''
								: 'pointer-events-none opacity-40 cursor-not-allowed'}"
							onclick={closeSidebar}
						>
							<MonitorSmartphone size={20} />
							<span class="font-medium">Cajas</span>
							{#if isActive('/dashboard/cajas')}
								<span class="absolute right-4 h-1.5 w-1.5 rounded-full bg-sidebar-icon"></span>
							{/if}
						</a>
					{/if}
				</nav>
			</div>

			<div class="flex flex-col gap-6 border-t border-sidebar-border pt-6">
				<div class="flex items-center justify-between px-2">
					<div class="flex items-center gap-3">
						<div
							class="flex h-10 w-10 items-center justify-center rounded-full bg-primario text-sm font-bold text-on-primario"
						>
							{empleadoActual?.usuario?.substring(0, 2).toUpperCase() || 'EM'}
						</div>
						<div class="flex flex-col">
							<span class="text-sm font-semibold text-white"
								>{empleadoActual?.nombre || 'Nombre'}</span
							>
							<span class="text-xs text-sidebar-heading">{empleadoActual?.rol || 'Rol'}</span>
						</div>
					</div>
					<button
						onclick={toggleTheme}
						class="rounded-lg p-2 text-sidebar-text hover:bg-sidebar-hover hover:text-sidebar-strong"
						title="Cambiar de modo (Oscuro/Claro)"
						aria-label="Cambiar tema"
					>
						{#if isDark}
							<Sun size={18} />
						{:else}
							<Moon size={18} />
						{/if}
					</button>
				</div>

				<button
					onclick={handleLogout}
					class="flex items-center gap-3 px-2 text-left text-sm font-medium hover:text-sidebar-strong"
				>
					<LogOut size={20} /> Cerrar sesión
				</button>
			</div>
		</aside>

		<main class="flex-1 overflow-y-auto bg-bg-primary">
			<header
				class="sticky top-0 z-30 flex items-center justify-between border-b border-border-color bg-bg-card px-4 py-3 md:px-8 md:py-4"
			>
				<div class="flex items-center gap-3">
					<button
						onclick={toggleSidebar}
						class="rounded-lg p-2 text-text-primary hover:bg-border-color md:hidden"
						aria-label="Abrir menú"
					>
						<Menu size={24} />
					</button>
					<div>
						<h1 class="text-lg font-bold text-text-primary md:text-xl">{pageTitle}</h1>
						<p class="text-xs text-text-secondary md:text-sm">{currentDate}</p>
					</div>
				</div>
				<div class="flex items-center gap-2 md:gap-3">
					<button
						type="button"
						class="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-border-color bg-bg-secondary px-2.5 py-2 text-xs font-semibold text-text-secondary transition-colors hover:bg-text-primary/5 hover:text-text-primary"
						onclick={abrirAtajos}
						title="Ver atajos de teclado (?)"
						aria-label="Ver atajos de teclado"
						aria-keyshortcuts="?"
					>
						<Keyboard size={16} />
						<span class="hidden sm:inline">Atajos</span>
						<kbd
							class="inline-flex h-5 min-w-5 items-center justify-center rounded border border-border-color bg-bg-card px-1 font-sans text-[11px] font-bold leading-none text-text-primary shadow-[inset_0_-1px_0_rgba(0,0,0,0.08)]"
							>?</kbd
						>
					</button>
					<div class="relative">
						<button
							type="button"
							class="relative rounded-full p-2 text-text-muted hover:bg-border-color hover:text-text-primary"
							onclick={toggleNotifications}
							aria-label="Notificaciones"
						>
							<Bell size={20} />
							{#if notificaciones.length > 0}
								<span
									class="absolute right-2 top-2 h-2 w-2 rounded-full bg-danger-color border-2 border-bg-card"
								></span>
							{/if}
						</button>
						{#if isNotificationsOpen}
							<div
								class="fixed inset-0 z-40"
								onclick={() => (isNotificationsOpen = false)}
								role="presentation"
							></div>

							<div
								class="absolute right-0 mt-2 w-80 rounded-xl border border-border-color bg-bg-card shadow-xl z-50 animate-modal-enter"
							>
								<div class="border-b border-border-color p-4">
									<h3 class="font-bold text-text-primary">Notificaciones</h3>
								</div>
								<div class="max-h-80 overflow-y-auto p-2">
									{#if loadingNotificaciones}
										<div class="p-4 text-center text-sm text-text-muted">Cargando...</div>
									{:else if notificaciones.length === 0}
										<div class="p-4 text-center text-sm text-text-muted">
											No hay notificaciones.
										</div>
									{:else}
										<div class="mb-2 rounded-lg border border-red-500/15 bg-danger-bg p-3 text-sm">
											<p class="font-semibold text-danger-color">
												{notificaciones.length} persona{notificaciones.length === 1 ? '' : 's'}
											</p>
											<p class="text-xs text-danger-color mt-0.5">
												han llegado al límite de fiado, dar aviso.
											</p>
										</div>
									{/if}
								</div>
							</div>
						{/if}
					</div>
				</div>
			</header>

			<div class="p-8">
				{@render children()}
			</div>
		</main>
	</div>

	<div class="fixed right-5 top-5 z-[9999] flex flex-col gap-3 pointer-events-none">
		{#each toast.toasts as t (t.id)}
			<div
				class="pointer-events-auto flex w-80 items-center gap-3 rounded-xl border bg-bg-card p-4 shadow-lg animate-modal-enter {t.type ===
				'success'
					? 'border-green-500/20 text-exito'
					: 'border-red-500/20 text-danger-color'}"
			>
				{#if t.type === 'success'}
					<div class="flex h-8 w-8 items-center justify-center rounded-full bg-exito/10">
						<svg
							xmlns="http://www.w3.org/2000/svg"
							width="16"
							height="16"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2.5"
							stroke-linecap="round"
							stroke-linejoin="round"
							><path d="M22 11.08V12a10 10 0 1 1-5.93-9.14" /><polyline
								points="22 4 12 14.01 9 11.01"
							/></svg
						>
					</div>
				{:else}
					<div class="flex h-8 w-8 items-center justify-center rounded-full bg-danger-color/10">
						<svg
							xmlns="http://www.w3.org/2000/svg"
							width="16"
							height="16"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2.5"
							stroke-linecap="round"
							stroke-linejoin="round"
							><circle cx="12" cy="12" r="10" /><line x1="12" y1="8" x2="12" y2="12" /><line
								x1="12"
								y1="16"
								x2="12.01"
								y2="16"
							/></svg
						>
					</div>
				{/if}
				<div class="flex-1">
					<p class="text-sm font-semibold">{t.message}</p>
				</div>
				<button
					type="button"
					class="cursor-pointer text-text-muted hover:text-text-primary"
					onclick={() => toast.dismiss(t.id)}
					aria-label="Cerrar"
				>
					<svg
						xmlns="http://www.w3.org/2000/svg"
						width="16"
						height="16"
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						stroke-linecap="round"
						stroke-linejoin="round"
						><line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" /></svg
					>
				</button>
			</div>
		{/each}
	</div>

	{#if atajosAbiertos}
		<AtajosTecladoModal onClose={cerrarAtajos} esAdmin={Boolean(empleadoActual?.es_admin)} />
	{/if}
{/if}
