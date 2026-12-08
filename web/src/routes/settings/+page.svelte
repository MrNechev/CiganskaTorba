<script lang="ts">
	import { Plus, Star, Trash2 } from '@lucide/svelte';
	import FolderPicker from '#lib/components/FolderPicker.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import { displayPath } from '#lib/paths.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { Bookmark } from '#lib/types.ts';

	let bookmarks = $state<Bookmark[]>([]);
	let pickerOpen = $state(false);

	async function load() {
		bookmarks = await api.get<Bookmark[]>('/bookmarks');
	}
	$effect(() => {
		load();
	});

	async function add(f: { root: string; rel: string }) {
		try {
			await api.post('/bookmarks', { root: f.root, rel: f.rel, label: '' });
			await load();
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	async function rename(b: Bookmark, label: string) {
		if (!label.trim() || label === b.label) return;
		await api.post('/bookmarks', { root: b.root, rel: b.rel, label });
		await load();
	}

	async function remove(b: Bookmark) {
		await api.del(`/bookmarks/${b.id}`);
		await load();
	}
</script>

<svelte:head><title>Settings · CiganskaTorba</title></svelte:head>

<h1 class="h1 mb-4">Settings</h1>

<section class="card p-4">
	<div class="mb-3 flex items-center justify-between">
		<h2 class="h2">Bookmarks</h2>
		<button class="btn btn-sm" onclick={() => (pickerOpen = true)}><Plus size={14} /> Add</button>
	</div>
	<ul class="divide-y divide-zinc-800">
		{#each bookmarks as b (b.id)}
			<li class="flex items-center gap-3 py-2 text-sm">
				<Star size={14} class="text-accent-400" />
				<input
					class="input max-w-48"
					value={b.label}
					onchange={(e) => rename(b, (e.target as HTMLInputElement).value)}
				/>
				<span class="truncate font-mono text-xs text-zinc-500">{displayPath(b)}</span>
				<button class="btn btn-ghost btn-sm ml-auto" onclick={() => remove(b)} aria-label="Delete">
					<Trash2 size={14} />
				</button>
			</li>
		{:else}
			<li class="py-2 text-sm text-zinc-500">No bookmarks yet.</li>
		{/each}
	</ul>
</section>

<FolderPicker bind:open={pickerOpen} title="Bookmark a folder" onselect={add} />
