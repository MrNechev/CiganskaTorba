<script lang="ts">
	import type { Progress } from '#lib/types.ts';
	let { progress }: { progress: Progress } = $props();
	const pct = $derived(
		progress.total > 0 ? Math.min(100, Math.round((progress.done / progress.total) * 100)) : 0
	);
</script>

{#if progress.total > 0}
	<div class="flex items-center gap-2 text-xs text-zinc-400">
		<div class="h-1.5 flex-1 overflow-hidden rounded bg-zinc-800">
			<div class="h-full bg-accent-500 transition-all" style="width: {pct}%"></div>
		</div>
		<span class="tabular-nums">{progress.done}/{progress.total}</span>
		{#if progress.label}<span class="truncate">{progress.label}</span>{/if}
	</div>
{/if}
