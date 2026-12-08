import { goto } from '$app/navigation';

export class ApiError extends Error {
	status: number;
	fields?: Record<string, string>;
	constructor(status: number, message: string, fields?: Record<string, string>) {
		super(message);
		this.status = status;
		this.fields = fields;
	}
}

const BASE = '/api/v1';

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
	const init: RequestInit = { method, credentials: 'same-origin', headers: {} };
	if (body !== undefined) {
		(init.headers as Record<string, string>)['Content-Type'] = 'application/json';
		init.body = JSON.stringify(body);
	}
	const res = await fetch(BASE + path, init);
	if (res.status === 401 && !path.startsWith('/auth/')) {
		const next = location.pathname + location.search;
		await goto(`/login?next=${encodeURIComponent(next)}`);
		throw new ApiError(401, 'not logged in');
	}
	if (res.status === 204) return undefined as T;
	const text = await res.text();
	let data: unknown = undefined;
	if (text) {
		try {
			data = JSON.parse(text);
		} catch {
			data = text;
		}
	}
	if (!res.ok) {
		const d = data as { error?: string; fields?: Record<string, string> } | string | undefined;
		const msg = typeof d === 'string' ? d : d?.error || res.statusText;
		throw new ApiError(res.status, msg, typeof d === 'object' ? d?.fields : undefined);
	}
	return data as T;
}

export const api = {
	get: <T>(path: string) => request<T>('GET', path),
	post: <T>(path: string, body?: unknown) => request<T>('POST', path, body ?? {}),
	put: <T>(path: string, body?: unknown) => request<T>('PUT', path, body ?? {}),
	del: <T>(path: string) => request<T>('DELETE', path)
};

export function errorMessage(e: unknown): string {
	if (e instanceof Error) return e.message;
	return String(e);
}

/** Query-string helper that drops empty values. */
export function qs(params: Record<string, string | number | boolean | undefined | null>): string {
	const sp = new URLSearchParams();
	for (const [k, v] of Object.entries(params)) {
		if (v === undefined || v === null || v === '' || v === false) continue;
		sp.set(k, String(v));
	}
	const s = sp.toString();
	return s ? `?${s}` : '';
}
