<script lang="ts">
	import { HardDrive, Lock } from '@lucide/svelte';
	import { api } from '#lib/api.ts';
	import type { Root } from '#lib/types.ts';

	let roots = $state<Root[]>([]);
	$effect(() => {
		api.get<{ roots: Root[] }>('/roots').then((r) => (roots = r.roots));
	});
</script>

<svelte:head><title>Dashboard · CiganskaTorba</title></svelte:head>

<h1 class="h1 mb-4">Dashboard</h1>
<section class="card p-4">
	<h2 class="h2 mb-3">Roots</h2>
	<ul class="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
		{#each roots as r (r.name)}
			<li class="flex items-center gap-2 rounded border border-zinc-800 px-3 py-2 text-sm">
				<HardDrive size={16} class="text-accent-400" />
				<span class="font-medium">{r.name}</span>
				<span class="truncate font-mono text-xs text-zinc-500">{r.path}</span>
				{#if !r.writable}<Lock size={12} class="ml-auto text-zinc-500" />{/if}
			</li>
		{:else}
			<li class="text-sm text-zinc-500">No roots mounted under /data.</li>
		{/each}
	</ul>
</section>
