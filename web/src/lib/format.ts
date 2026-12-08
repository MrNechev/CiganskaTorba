/** Human-readable byte size, e.g. 1536 -> "1.5 KB". */
export function formatBytes(n: number): string {
	if (!Number.isFinite(n) || n < 0) return '—';
	const units = ['B', 'KB', 'MB', 'GB', 'TB'];
	let i = 0;
	while (n >= 1024 && i < units.length - 1) {
		n /= 1024;
		i++;
	}
	return `${i === 0 ? n : n.toFixed(1)} ${units[i]}`;
}

/** Duration in ms -> "1h 2m 3s". */
export function formatDuration(ms: number): string {
	if (!Number.isFinite(ms) || ms < 0) return '—';
	const s = Math.floor(ms / 1000);
	const h = Math.floor(s / 3600);
	const m = Math.floor((s % 3600) / 60);
	const sec = s % 60;
	if (h) return `${h}h ${m}m ${sec}s`;
	if (m) return `${m}m ${sec}s`;
	return `${sec}s`;
}

/** Relative time like "3 min ago". */
export function timeAgo(iso: string | null | undefined, now = Date.now()): string {
	if (!iso) return '—';
	const d = (now - new Date(iso).getTime()) / 1000;
	if (d < 45) return 'just now';
	if (d < 3600) return `${Math.round(d / 60)} min ago`;
	if (d < 86400) return `${Math.round(d / 3600)} h ago`;
	if (d < 86400 * 30) return `${Math.round(d / 86400)} d ago`;
	return new Date(iso).toLocaleDateString();
}

export function formatDateTime(iso: string | null | undefined): string {
	if (!iso) return '—';
	return new Date(iso).toLocaleString();
}

export function isActive(status: string): boolean {
	return status === 'queued' || status === 'running';
}

/** Split help text into paragraphs: blank lines separate paragraphs, single newlines are soft wraps. */
export function paragraphs(text: string): string[] {
	return text
		.split(/\n\s*\n/)
		.map((p) => p.replace(/\s*\n\s*/g, ' ').trim())
		.filter(Boolean);
}

/** "1 file", "3 files"; the plural defaults to singular + "s". */
export function plural(n: number, singular: string, pluralForm = singular + 's'): string {
	return `${n.toLocaleString()} ${n === 1 ? singular : pluralForm}`;
}
