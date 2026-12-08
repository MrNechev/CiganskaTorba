import type { FolderRef } from './types';

/** Join root-relative path segments. */
export function joinRel(a: string, b: string): string {
	if (!a) return b;
	if (!b) return a;
	return `${a.replace(/\/+$/, '')}/${b.replace(/^\/+/, '')}`;
}

/** Parent of a root-relative path ('' for top level). */
export function parentRel(rel: string): string {
	const i = rel.lastIndexOf('/');
	return i < 0 ? '' : rel.slice(0, i);
}

/** Display form: "root/rel". */
export function displayPath(f: FolderRef | null | undefined): string {
	if (!f) return '';
	return f.rel ? `${f.root}/${f.rel}` : f.root;
}

/** Breadcrumb segments for a rel path. */
export function crumbs(rel: string): { name: string; rel: string }[] {
	if (!rel) return [];
	const parts = rel.split('/');
	return parts.map((name, i) => ({ name, rel: parts.slice(0, i + 1).join('/') }));
}

const RECENT_KEY = 'ct.recentFolders';

export function recentFolders(): FolderRef[] {
	try {
		const v = JSON.parse(localStorage.getItem(RECENT_KEY) || '[]');
		return Array.isArray(v) ? v.slice(0, 10) : [];
	} catch {
		return [];
	}
}

export function pushRecentFolder(f: FolderRef) {
	const list = recentFolders().filter((x) => !(x.root === f.root && x.rel === f.rel));
	list.unshift({ root: f.root, rel: f.rel });
	localStorage.setItem(RECENT_KEY, JSON.stringify(list.slice(0, 10)));
}
