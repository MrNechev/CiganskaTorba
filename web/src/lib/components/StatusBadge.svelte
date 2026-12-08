<script lang="ts">
	import type { JobStatus } from '#lib/types.ts';

	let { status }: { status: JobStatus | string } = $props();

	const styles: Record<string, string> = {
		queued: 'bg-zinc-800 text-zinc-300',
		running: 'bg-sky-900/70 text-sky-200',
		succeeded: 'bg-emerald-900/70 text-emerald-200',
		failed: 'bg-red-900/70 text-red-200',
		cancelled: 'bg-zinc-800 text-zinc-400',
		'stopped-resumable': 'bg-amber-900/70 text-amber-200'
	};
	const labels: Record<string, string> = { 'stopped-resumable': 'stopped (resumable)' };
</script>

<span class="badge {styles[status] ?? 'bg-zinc-800'}">
	{#if status === 'running'}<span class="h-1.5 w-1.5 animate-pulse rounded-full bg-sky-300"
		></span>{/if}
	{labels[status] ?? status}
</span>
