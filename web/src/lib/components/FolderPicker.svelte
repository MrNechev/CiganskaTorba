<script lang="ts">
	import {
		Bookmark as BookmarkIcon,
		ChevronRight,
		Clock,
		Folder,
		FolderPlus,
		HardDrive,
		Lock,
		Star
	} from '@lucide/svelte';
	import Modal from './Modal.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import {
		crumbs,
		displayPath,
		joinRel,
		parentRel,
		pushRecentFolder,
		recentFolders
	} from '#lib/paths.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { Bookmark, FolderRef, Listing, Root } from '#lib/types.ts';

	let {
		open = $bindable(false),
		value = null,
		requireWritable = false,
		title = 'Choose a folder',
		onselect
	}: {
		open?: boolean;
		value?: FolderRef | null;
		requireWritable?: boolean;
		title?: string;
		onselect: (f: FolderRef & { path: string }) => void;
	} = $props();

	let roots = $state<Root[]>([]);
	let bookmarks = $state<Bookmark[]>([]);
	let recents = $state<FolderRef[]>([]);
	let current = $state<FolderRef | null>(null);
	let listing = $state<Listing | null>(null);
	let loading = $state(false);
	let error = $state('');
	let showHidden = $state(false);
	let newName = $state('');
	let creating = $state(false);
	let pasted = $state('');

	const currentRoot = $derived(roots.find((r) => r.name === current?.root));
	const canSelect = $derived(!!listing && (!requireWritable || listing.writable));

	$effect(() => {
		if (open) init();
	});

	async function init() {
		error = '';
		recents = recentFolders();
		try {
			const [r, b] = await Promise.all([
				api.get<{ roots: Root[] }>('/roots'),
				api.get<Bookmark[]>('/bookmarks')
			]);
			roots = r.roots;
			bookmarks = b;
			if (value?.root && roots.some((x) => x.name === value!.root)) {
				await go({ root: value.root, rel: value.rel });
			} else {
				current = null;
				listing = null;
			}
		} catch (e) {
			error = errorMessage(e);
		}
	}

	async function go(f: FolderRef) {
		loading = true;
		error = '';
		try {
			listing = await api.get<Listing>(
				`/fs/browse?root=${encodeURIComponent(f.root)}&rel=${encodeURIComponent(f.rel)}`
			);
			current = { root: listing.root, rel: listing.rel };
		} catch (e) {
			error = errorMessage(e);
		} finally {
			loading = false;
		}
	}

	async function mkdir() {
		if (!current || !newName.trim()) return;
		try {
			const r = await api.post<FolderRef>('/fs/mkdir', { ...current, name: newName.trim() });
			newName = '';
			creating = false;
			await go(r);
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	async function resolvePasted() {
		if (!pasted.trim()) return;
		try {
			const r = await api.post<FolderRef>('/fs/resolve', { path: pasted.trim() });
			pasted = '';
			await go(r);
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	async function bookmarkCurrent() {
		if (!current) return;
		try {
			const b = await api.post<Bookmark>('/bookmarks', { ...current, label: '' });
			bookmarks = [...bookmarks.filter((x) => x.id !== b.id), b];
			toast(`Bookmarked ${displayPath(current)}`, 'success');
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	function choose() {
		if (!current || !listing) return;
		pushRecentFolder(current);
		onselect({ ...current, path: listing.path });
		open = false;
	}

	const visible = $derived(
		(listing?.entries ?? []).filter((e) => e.dir && (showHidden || !e.hidden))
	);
</script>

<Modal bind:open {title} size="lg">
	<div class="flex flex-col gap-3 md:flex-row">
		<!-- sidebar: roots, bookmarks, recents -->
		<aside class="flex shrink-0 flex-col gap-3 text-sm md:w-52">
			<div>
				<div class="mb-1 text-xs font-semibold text-zinc-500 uppercase">Roots</div>
				{#each roots as r (r.name)}
					<button
						class="flex w-full items-center gap-2 rounded px-2 py-1 text-left hover:bg-zinc-800 {current?.root ===
						r.name
							? 'bg-zinc-800'
							: ''}"
						onclick={() => go({ root: r.name, rel: '' })}
					>
						<HardDrive size={14} />
						<span class="truncate">{r.name}</span>
						{#if !r.writable}<Lock size={12} class="ml-auto text-zinc-500" />{/if}
					</button>
				{:else}
					<p class="text-xs text-zinc-500">
						No roots. Mount directories under /data in docker-compose.yml.
					</p>
				{/each}
			</div>
			{#if bookmarks.length}
				<div>
					<div class="mb-1 text-xs font-semibold text-zinc-500 uppercase">Bookmarks</div>
					{#each bookmarks as b (b.id)}
						<button
							class="flex w-full items-center gap-2 rounded px-2 py-1 text-left hover:bg-zinc-800"
							title={displayPath(b)}
							onclick={() => go(b)}
						>
							<Star size={14} class="text-accent-400" />
							<span class="truncate">{b.label}</span>
						</button>
					{/each}
				</div>
			{/if}
			{#if recents.length}
				<div>
					<div class="mb-1 text-xs font-semibold text-zinc-500 uppercase">Recent</div>
					{#each recents as f (f.root + '/' + f.rel)}
						<button
							class="flex w-full items-center gap-2 rounded px-2 py-1 text-left hover:bg-zinc-800"
							title={displayPath(f)}
							onclick={() => go(f)}
						>
							<Clock size={14} />
							<span class="truncate">{displayPath(f)}</span>
						</button>
					{/each}
				</div>
			{/if}
		</aside>

		<!-- main: breadcrumb + listing -->
		<section class="min-w-0 flex-1">
			<form
				class="mb-2 flex gap-2"
				onsubmit={(e) => {
					e.preventDefault();
					resolvePasted();
				}}
			>
				<input
					class="input font-mono text-xs"
					placeholder="Paste a path, e.g. /data/array/media"
					bind:value={pasted}
				/>
				<button class="btn btn-sm" type="submit">Go</button>
			</form>

			{#if current}
				<nav class="mb-2 flex flex-wrap items-center gap-1 text-sm">
					<button class="link" onclick={() => go({ root: current!.root, rel: '' })}>
						{current.root}
					</button>
					{#each crumbs(current.rel) as c (c.rel)}
						<ChevronRight size={14} class="text-zinc-600" />
						<button class="link" onclick={() => go({ root: current!.root, rel: c.rel })}>
							{c.name}
						</button>
					{/each}
					{#if currentRoot && !currentRoot.writable}
						<span class="badge ml-2 bg-zinc-800 text-zinc-400"><Lock size={12} /> read-only</span>
					{/if}
				</nav>
				<div class="mb-2 flex flex-wrap items-center gap-2">
					{#if current.rel}
						<button
							class="btn btn-sm"
							onclick={() => go({ root: current!.root, rel: parentRel(current!.rel) })}
						>
							Up
						</button>
					{/if}
					{#if listing?.writable}
						<button class="btn btn-sm" onclick={() => (creating = !creating)}>
							<FolderPlus size={14} /> New folder
						</button>
					{/if}
					<button class="btn btn-sm" onclick={bookmarkCurrent}>
						<BookmarkIcon size={14} /> Bookmark
					</button>
					<label class="ml-auto flex items-center gap-1 text-xs text-zinc-400">
						<input type="checkbox" class="rounded" bind:checked={showHidden} /> hidden
					</label>
				</div>
				{#if creating}
					<form
						class="mb-2 flex gap-2"
						onsubmit={(e) => {
							e.preventDefault();
							mkdir();
						}}
					>
						<input class="input" placeholder="Folder name" bind:value={newName} />
						<button class="btn btn-sm btn-primary" type="submit">Create</button>
					</form>
				{/if}
				<div class="h-72 overflow-auto rounded border border-zinc-800">
					{#if loading}
						<p class="p-3 text-sm text-zinc-500">Loading…</p>
					{:else}
						{#each visible as e (e.name)}
							<button
								class="flex w-full items-center gap-2 border-b border-zinc-800/60 px-3 py-1.5 text-left text-sm hover:bg-zinc-800"
								onclick={() => go({ root: current!.root, rel: joinRel(current!.rel, e.name) })}
							>
								<Folder size={14} class="text-accent-400" />
								<span class="truncate {e.hidden ? 'text-zinc-500' : ''}">{e.name}</span>
							</button>
						{:else}
							<p class="p-3 text-sm text-zinc-500">No sub-folders.</p>
						{/each}
						{#if listing && listing.files > 0}
							<p class="px-3 py-1.5 text-xs text-zinc-500">
								{listing.files} file{listing.files === 1 ? '' : 's'}
							</p>
						{/if}
					{/if}
				</div>
			{:else}
				<p class="p-3 text-sm text-zinc-500">Pick a root on the left.</p>
			{/if}
			{#if error}<p class="mt-2 text-sm text-red-400">{error}</p>{/if}
		</section>
	</div>

	{#snippet footer()}
		<div class="mr-auto self-center truncate font-mono text-xs text-zinc-400">
			{listing?.path ?? ''}
		</div>
		<button class="btn" onclick={() => (open = false)}>Cancel</button>
		<button class="btn btn-primary" disabled={!canSelect} onclick={choose}>
			{requireWritable && listing && !listing.writable ? 'Read-only' : 'Select'}
		</button>
	{/snippet}
</Modal>
