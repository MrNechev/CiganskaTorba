<script lang="ts">
	import { AlertTriangle, FileUp, RefreshCw, Search, Star } from '@lucide/svelte';
	import ImportDialog from '#lib/components/ImportDialog.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { ToolView } from '#lib/types.ts';

	let tools = $state<ToolView[]>([]);
	let q = $state('');
	let importOpen = $state(false);
	let loading = $state(true);

	async function load() {
		tools = await api.get<ToolView[]>('/tools');
		loading = false;
	}
	$effect(() => {
		load();
	});

	async function reload() {
		try {
			tools = await api.post<ToolView[]>('/tools/reload');
			toast('Tools reloaded', 'success');
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	const filtered = $derived(
		tools.filter((t) => {
			const s = q.trim().toLowerCase();
			if (!s) return true;
			return [t.title, t.slug, t.description, t.category].some((x) =>
				(x ?? '').toLowerCase().includes(s)
			);
		})
	);
	const groups = $derived.by(() => {
		const m = new Map<string, ToolView[]>();
		for (const t of filtered) {
			const c = t.category || 'Other';
			if (!m.has(c)) m.set(c, []);
			m.get(c)!.push(t);
		}
		return [...m.entries()];
	});
</script>

<svelte:head><title>Tools · CiganskaTorba</title></svelte:head>

<div class="mb-4 flex flex-wrap items-center gap-2">
	<h1 class="h1 mr-auto">Tools</h1>
	<div class="relative">
		<Search size={14} class="absolute top-2.5 left-2.5 text-zinc-500" />
		<input class="input w-56 pl-8" placeholder="Search tools" bind:value={q} />
	</div>
	<button class="btn" onclick={reload}><RefreshCw size={14} /> Reload tools</button>
	<button class="btn btn-primary" onclick={() => (importOpen = true)}>
		<FileUp size={14} /> Import script
	</button>
</div>

{#if loading}
	<p class="text-sm text-zinc-500">Loading…</p>
{:else if groups.length === 0}
	<p class="text-sm text-zinc-500">No tools match.</p>
{/if}

{#each groups as [cat, list] (cat)}
	<section class="mb-6">
		<h2 class="mb-2 text-xs font-semibold tracking-wide text-zinc-500 uppercase">{cat}</h2>
		<div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
			{#each list as t (t.slug)}
				<a
					href="/tools/{t.slug}"
					class="card block p-4 transition hover:border-zinc-600 {t.valid ? '' : 'border-red-900'}"
				>
					<div class="flex items-start gap-2">
						<h3 class="font-medium text-zinc-100">
							{t.title}{#if t.settings?.pinned}<Star
									size={12}
									class="ml-1 inline text-accent-400"
									fill="currentColor"
									aria-label="pinned"
								/>{/if}
						</h3>
						{#if !t.builtin}<span class="badge ml-auto bg-zinc-800 text-zinc-400">user</span>{/if}
					</div>
					<p class="mt-1 line-clamp-2 text-sm text-zinc-400">{t.description}</p>
					{#if !t.valid}
						<p class="mt-2 flex items-start gap-1 text-xs text-red-400">
							<AlertTriangle size={12} class="mt-0.5 shrink-0" />
							<span class="line-clamp-3">{t.error}</span>
						</p>
					{/if}
				</a>
			{/each}
		</div>
	</section>
{/each}

<ImportDialog bind:open={importOpen} />
