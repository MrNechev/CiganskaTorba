import type { Param } from './types';

/** Initial form value for a param (default or empty). */
export function initialValue(p: Param): unknown {
	const d = p.default;
	switch (p.type) {
		case 'bool':
			return d === true || d === 'true' || d === 1;
		case 'multiselect':
			return Array.isArray(d) ? [...d] : [];
		case 'urls':
			return Array.isArray(d) ? d.join('\n') : ((d as string) ?? '');
		case 'int':
			return d ?? null;
		case 'folder':
			return d ?? null;
		default:
			return d ?? '';
	}
}

/** Convert a stored job param value back into a form value. */
export function formValue(p: Param, v: unknown): unknown {
	if (v === undefined || v === null) return initialValue(p);
	if (p.type === 'urls' && Array.isArray(v)) return v.join('\n');
	return v;
}

/** Value sent to the API (empty strings/null dropped). */
export function apiValue(p: Param, v: unknown): unknown {
	if (v === '' || v === null || v === undefined) return undefined;
	if (p.type === 'int' && typeof v === 'string') return v.trim() === '' ? undefined : Number(v);
	return v;
}

/** Item IDs found in the URL params with the tool's url_id regex (Go syntax → JS). */
export function extractIDs(pattern: string | undefined, text: string): string[] {
	if (!pattern) return [];
	let re: RegExp;
	try {
		re = new RegExp(pattern.replace(/\(\?P</g, '(?<'), 'g');
	} catch {
		return [];
	}
	const ids = new Set<string>();
	for (const m of text.matchAll(re)) {
		const id = m.groups?.id;
		if (id) ids.add(id);
	}
	return [...ids];
}
