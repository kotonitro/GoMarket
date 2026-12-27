export interface ModuloNavegacion {
	tecla: string;
	nombre: string;
	href: string;
	soloAdmin: boolean;
}

export const MODULOS_NAVEGACION: ModuloNavegacion[] = [
	{ tecla: '1', nombre: 'Dashboard', href: '/dashboard', soloAdmin: false },
	{ tecla: '2', nombre: 'Ventas', href: '/dashboard/ventas', soloAdmin: false },
	{ tecla: '3', nombre: 'Productos', href: '/dashboard/productos', soloAdmin: false },
	{ tecla: '4', nombre: 'Clientes', href: '/dashboard/clientes', soloAdmin: false },
	{ tecla: '5', nombre: 'Promociones', href: '/dashboard/promociones', soloAdmin: false },
	{ tecla: '6', nombre: 'Empleados', href: '/dashboard/empleados', soloAdmin: true },
	{ tecla: '7', nombre: 'Roles', href: '/dashboard/roles', soloAdmin: true },
	{ tecla: '8', nombre: 'Cajas', href: '/dashboard/cajas', soloAdmin: true }
];
