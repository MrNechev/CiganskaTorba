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
