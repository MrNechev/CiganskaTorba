<script lang="ts">
	import { goto } from '$app/navigation';
	import { Download, RotateCcw } from '@lucide/svelte';
	import StatusBadge from '../StatusBadge.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import { timeAgo } from '#lib/format.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { JobView, ToolboxView } from '#lib/types.ts';

	let tb = $state<ToolboxView | null>(null);
	let pre = $state(false);
	let busy = $state(false);

	async function load() {
		try {
			tb = await api.get<ToolboxView>('/toolbox');
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}
	$effect(() => {
		load();
	});

	async function update() {
		busy = true;
		try {
			const j = await api.post<JobView>('/toolbox/update', { pre });
			goto(`/jobs/${j.id}`);
		} catch (e) {
			toast(errorMessage(e), 'error');
		} finally {
			busy = false;
		}
	}

	async function reset() {
		if (!confirm('Remove the updated downloaders and use the versions built into the image?'))
			return;
		busy = true;
		try {
			tb = await api.del<ToolboxView>('/toolbox/overlay');
			toast('Using the image versions again', 'success');
		} catch (e) {
			toast(errorMessage(e), 'error');
		} finally {
			busy = false;
		}
	}
</script>

<section id="toolbox" class="card mt-4 p-4">
	<h2 class="h2 mb-1">Toolbox</h2>
	<p class="mb-3 text-sm text-zinc-400">
		When a site changes and downloads start failing, a newer yt-dlp or gallery-dl usually fixes it.
		<b>Update downloaders</b> installs the latest releases into <code>/config</code>; they are used
		instead of the image's versions until you reset them or an image upgrade brings the same or
		newer versions.
	</p>
	{#if tb}
		<table class="mb-3 w-full max-w-xl text-sm">
			<thead class="text-left text-xs text-zinc-500">
				<tr>
					<th class="py-1 font-normal">Package</th><th class="font-normal">Image</th><th
						class="font-normal"
					>
						Updated
					</th><th class="font-normal">In use</th>
				</tr>
			</thead>
			<tbody>
				{#each tb.packages as p (p.name)}
					<tr class="border-t border-zinc-800">
						<td class="py-1 font-mono text-xs">{p.name}</td>
						<td class="font-mono text-xs text-zinc-400">{p.image || '–'}</td>
						<td class="font-mono text-xs text-zinc-400">
							{p.overlay || '–'}{#if p.stale}<span
									class="ml-1 font-sans text-amber-300"
									title="Older than the image's version: reset or update again"
								>
									older
								</span>{/if}
						</td>
						<td class="font-mono text-xs {p.overlay && tb.overlay ? 'text-emerald-300' : ''}">
							{p.active || '–'}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
		<p class="mb-3 text-xs text-zinc-500">
			{#each tb.programs as p, i (p.name)}{i ? ' · ' : ''}{p.name}
				<span class="font-mono text-zinc-400">{p.version || 'not installed'}</span>{/each}
		</p>
		<div class="flex flex-wrap items-center gap-3">
			<button class="btn btn-primary" disabled={busy || tb.updating} onclick={update}>
				<Download size={14} />
				{tb.updating ? 'Updating…' : 'Update downloaders'}
			</button>
			<label class="flex items-center gap-2 text-sm">
				<input type="checkbox" class="rounded" bind:checked={pre} /> include pre-releases (yt-dlp nightly)
			</label>
			{#if tb.overlay}
				<button class="btn" disabled={busy || tb.updating} onclick={reset}>
					<RotateCcw size={14} /> Reset to image versions
				</button>
			{/if}
		</div>
		{#if tb.last_update}
			<p class="mt-2 flex items-center gap-1 text-xs text-zinc-500">
				Last update: <a class="link" href="/jobs/{tb.last_update.id}">job #{tb.last_update.id}</a>
				<StatusBadge status={tb.last_update.status} />
				{timeAgo(tb.last_update.created_at)}. Schedule the
				<a class="link" href="/tools/{tb.update_tool}">Update downloaders</a> tool to do this regularly.
			</p>
		{/if}
	{/if}
</section>
