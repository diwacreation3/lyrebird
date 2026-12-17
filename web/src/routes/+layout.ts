import { redirect } from '@sveltejs/kit';
import { auth } from '#lib/auth.svelte.js';
import '../app.css';

export const ssr = false;
export const prerender = false;

const PUBLIC_PREFIXES = ['/login', '/dev'];

export async function load({ url }) {
	await auth.check();

	const path = url.pathname;
	const isPublic = PUBLIC_PREFIXES.some((p) => path === p || path.startsWith(p + '/'));

	if (!auth.current && !isPublic) {
		throw redirect(302, '/login');
	}
	if (auth.current && path === '/login') {
		throw redirect(302, '/');
	}
}
