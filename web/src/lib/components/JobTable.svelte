<script lang="ts">
	import ProgressBar from './ProgressBar.svelte';
	import StatusBadge from './StatusBadge.svelte';
	import { formatDuration, timeAgo } from '#lib/format.ts';
	import type { JobView } from '#lib/types.ts';

	let { jobs, compact = false }: { jobs: JobView[]; compact?: boolean } = $props();

	function summary(j: JobView): string {
		const vals = Object.values(j.params ?? {})
			.filter((v) => typeof v === 'string' || Array.isArray(v))
			.map((v) => (Array.isArray(v) ? v.join(' ') : String(v)))
			.filter(Boolean);
		return vals.join(' · ');
	}
</script>

<div class="overflow-x-auto">
	<table class="w-full text-left text-sm">
		<thead class="text-xs text-zinc-500">
			<tr class="border-b border-zinc-800">
				<th class="py-2 pr-3 font-medium">#</th>
				<th class="py-2 pr-3 font-medium">Tool</th>
				<th class="py-2 pr-3 font-medium">Status</th>
				{#if !compact}<th class="py-2 pr-3 font-medium">Parameters</th>
					<th class="py-2 pr-3 font-medium">Output</th>{/if}
				<th class="py-2 pr-3 font-medium">Started</th>
				<th class="py-2 font-medium">Duration</th>
			</tr>
		</thead>
		<tbody>
			{#each jobs as j (j.id)}
				<tr class="border-b border-zinc-800/60 hover:bg-zinc-900">
					<td class="py-2 pr-3"><a class="link" href="/jobs/{j.id}">{j.id}</a></td>
					<td class="py-2 pr-3">
						<a href="/jobs/{j.id}" class="hover:underline">{j.tool_title}</a>
					</td>
					<td class="py-2 pr-3">
						<StatusBadge status={j.status} />
						{#if j.status === 'running' && j.progress.total > 0}
							<div class="mt-1 w-40"><ProgressBar progress={j.progress} /></div>
						{/if}
					</td>
					{#if !compact}
						<td
							class="max-w-xs truncate py-2 pr-3 font-mono text-xs text-zinc-400"
							title={summary(j)}
						>
							{summary(j)}
						</td>
						<td class="max-w-xs truncate py-2 pr-3 font-mono text-xs text-zinc-400">
							{j.out ? `${j.out.root}/${j.out.rel}` : ''}
						</td>
					{/if}
					<td class="py-2 pr-3 whitespace-nowrap text-zinc-400">
						{timeAgo(j.started_at ?? j.created_at)}
					</td>
					<td class="py-2 whitespace-nowrap text-zinc-400">
						{j.duration_ms === null ? '—' : formatDuration(j.duration_ms)}
					</td>
				</tr>
			{:else}
				<tr><td colspan="7" class="py-4 text-center text-zinc-500">No jobs.</td></tr>
			{/each}
		</tbody>
	</table>
</div>
