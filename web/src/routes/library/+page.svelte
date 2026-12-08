<script lang="ts">
	import {
		Archive,
		FolderInput,
		FolderOpen,
		RefreshCw,
		Search,
		Unlink,
		Eraser
	} from '@lucide/svelte';
	import AdoptDialog from '#lib/components/AdoptDialog.svelte';
	import { api, errorMessage, qs } from '#lib/api.ts';
	import { formatBytes, formatDateTime, formatDuration, plural, timeAgo } from '#lib/format.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type {
		AdoptResult,
		LibraryFolder,
		LibraryItem,
		LibraryStats,
		ScanResult
	} from '#lib/types.ts';

	let folders = $state<LibraryFolder[] | null>(null);
	let stats = $state<LibraryStats | null>(null);
	let adoptOpen = $state(false);
	let scanning = $state<Record<number, boolean>>({});
	let unrecognised = $state<Record<number, { path: string; size: number }[]>>({});

	let q = $state('');
	let results = $state<LibraryItem[] | null>(null);
	let searching = $state(false);

	async function load() {
		try {
			const [f, s] = await Promise.all([
				api.get<LibraryFolder[]>('/library/folders'),
				api.get<LibraryStats>('/library/stats')
			]);
			folders = f;
			stats = s;
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}
	$effect(() => {
		load();
	});

	async function rescan(f: LibraryFolder) {
		scanning[f.id] = true;
		try {
			const r = await api.post<{ folder: LibraryFolder; scan: ScanResult }>(
				`/library/folders/${f.id}/rescan`
			);
			toast(
				`Scanned ${plural(r.scan.files, 'file')} in ${formatDuration(r.scan.duration_ms)}: ${r.scan.new} new, ${r.scan.missing} missing`,
				'success'
			);
			delete unrecognised[f.id];
			await load();
		} catch (e) {
			toast(errorMessage(e), 'error');
		} finally {
			scanning[f.id] = false;
		}
	}

	async function unlink(f: LibraryFolder) {
		if (
			!confirm(
				`Remove ${f.root}/${f.rel} from the library?\n\nFiles stay on disk, but its items stop counting as downloaded (unless an enclosing library folder covers them).`
			)
		)
			return;
		try {
			await api.del(`/library/folders/${f.id}`);
			await load();
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	async function toggleUnrecognised(f: LibraryFolder) {
		if (unrecognised[f.id]) {
			delete unrecognised[f.id];
			return;
		}
		try {
			unrecognised[f.id] = await api.get(`/library/folders/${f.id}/unrecognised?limit=200`);
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	async function search(e?: SubmitEvent) {
		e?.preventDefault();
		if (!q.trim()) {
			results = null;
			return;
		}
		searching = true;
		try {
			results = await api.get<LibraryItem[]>(`/library/items${qs({ q: q.trim() })}`);
		} catch (err) {
			toast(errorMessage(err), 'error');
		} finally {
			searching = false;
		}
	}

	async function forget(it: LibraryItem) {
		if (
			!confirm(
				`Forget ${it.platform} item ${it.id}?\n\nIts files stay on disk, but the next run downloads it again.`
			)
		)
			return;
		try {
			await api.del(
				`/library/items/${encodeURIComponent(it.platform)}/${encodeURIComponent(it.id)}`
			);
			toast(`Forgot ${it.id}`, 'success');
			await Promise.all([search(), load()]);
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	function adopted(r: AdoptResult) {
		let msg = `Adopted: ${plural(r.folder.counts.present, 'file')} recognised`;
		if (r.archive_entries_imported)
			msg += `, ${plural(r.archive_entries_imported, 'archive entry', 'archive entries')} imported`;
		toast(msg, 'success');
		load();
	}

	const path = (f: { root: string; rel: string }) => (f.rel ? `${f.root}/${f.rel}` : f.root);
</script>

<svelte:head><title>Library · CiganskaTorba</title></svelte:head>

<div class="mb-4 flex items-center gap-3">
	<h1 class="h1 mr-auto">Library</h1>
	<button class="btn" onclick={() => (adoptOpen = true)}>
		<FolderInput size={14} /> Adopt a folder
	</button>
</div>

<p class="mb-4 max-w-3xl text-sm text-zinc-400">
	Every tool output folder is indexed: files there, including ones you copy in yourself, count as
	downloaded, and later runs skip them. Folders are rescanned before and after each job and
	periodically.
	<a
		class="link"
		href="https://github.com/MrNechev/CiganskaTorba/blob/main/docs/library-and-dedup.md"
	>
		How it works
	</a>
</p>

{#if stats}
	<div class="mb-4 grid grid-cols-2 gap-3 sm:grid-cols-4">
		<div class="card p-3">
			<div class="text-xl font-semibold">{stats.items.toLocaleString()}</div>
			<div class="text-xs text-zinc-500">
				items{#if Object.keys(stats.by_platform).length}:
					{Object.entries(stats.by_platform)
						.map(([p, n]) => `${n.toLocaleString()} ${p}`)
						.join(', ')}{/if}
			</div>
		</div>
		<div class="card p-3">
			<div class="text-xl font-semibold">{stats.files.toLocaleString()}</div>
			<div class="text-xs text-zinc-500">files · {formatBytes(stats.bytes)}</div>
		</div>
		<div class="card p-3">
			<div class="text-xl font-semibold">{stats.missing.toLocaleString()}</div>
			<div class="text-xs text-zinc-500">deleted from disk (still skipped)</div>
		</div>
		<div class="card p-3">
			<div class="text-xl font-semibold">{stats.folders}</div>
			<div class="text-xs text-zinc-500">library folders</div>
		</div>
	</div>
{/if}

<section class="card mb-4 p-4">
	<h2 class="h2 mb-2">Find an item</h2>
	<form class="flex gap-2" onsubmit={search}>
		<input
			class="input"
			type="search"
			placeholder="Item id (shortcode, video id) or part of a file name"
			bind:value={q}
		/>
		<button class="btn" disabled={searching}><Search size={14} /> Search</button>
	</form>
	{#if results}
		{#if results.length === 0}
			<p class="mt-3 text-sm text-zinc-500">Nothing found.</p>
		{:else}
			<ul class="mt-3 flex flex-col divide-y divide-zinc-800">
				{#each results as it (it.platform + it.id)}
					<li class="flex items-start gap-3 py-2 text-sm">
						<div class="min-w-0 flex-1">
							<p>
								<span class="badge bg-zinc-800 text-zinc-300">{it.platform}</span>
								<span class="font-mono">{it.id}</span>
							</p>
							<ul class="mt-1 flex flex-col gap-0.5 text-xs text-zinc-400">
								{#each it.files as f (f.source + f.path + f.part)}
									<li class="break-all">
										{#if f.source === 'archive'}
											<Archive size={12} class="inline text-zinc-500" /> archive entry in
										{/if}
										<span class="font-mono">{f.display}</span>
										<span class="text-zinc-500">
											· {f.state}{#if f.size}
												· {formatBytes(f.size)}{/if} · {timeAgo(f.seen_at)}
											{#if f.job_id}· <a class="link" href="/jobs/{f.job_id}">
													job #{f.job_id}
												</a>{/if}
										</span>
									</li>
								{/each}
							</ul>
						</div>
						<button
							class="btn btn-sm"
							onclick={() => forget(it)}
							title="Download it again next time"
						>
							<Eraser size={14} /> Forget
						</button>
					</li>
				{/each}
			</ul>
		{/if}
	{/if}
</section>

<section>
	<h2 class="h2 mb-2">Folders</h2>
	{#if folders && folders.length === 0}
		<div class="card p-6 text-center text-sm text-zinc-400">
			<FolderOpen class="mx-auto mb-2 text-zinc-600" size={28} />
			No library folders yet. A tool's output folder is added on its first run; use
			<button class="link" onclick={() => (adoptOpen = true)}>Adopt a folder</button> for an existing
			collection.
		</div>
	{:else if folders}
		<div class="flex flex-col gap-2">
			{#each folders as f (f.id)}
				<div class="card p-3 text-sm">
					<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
						<span class="font-mono text-xs break-all">{path(f)}</span>
						<span class="badge bg-zinc-800 text-zinc-300">{f.tool_title || f.tool}</span>
						{#if !f.recursive}<span class="badge bg-zinc-800 text-zinc-500">
								this folder only
							</span>{/if}
						{#if !f.auto_linked}<span class="badge bg-accent-500/15 text-accent-400">
								adopted
							</span>{/if}
						<div class="ml-auto flex gap-1">
							<button
								class="btn btn-ghost btn-sm"
								disabled={scanning[f.id]}
								onclick={() => rescan(f)}
								title="Rescan"
							>
								<RefreshCw size={14} class={scanning[f.id] ? 'animate-spin' : ''} /> Rescan
							</button>
							<button
								class="btn btn-ghost btn-sm"
								onclick={() => unlink(f)}
								aria-label="Remove {path(f)} from the library"
								title="Remove from the library"
							>
								<Unlink size={14} />
							</button>
						</div>
					</div>
					<div class="mt-1 flex flex-wrap gap-x-4 text-xs text-zinc-400">
						<span>
							<b class="text-zinc-200">{f.counts.present}</b>
							{f.counts.present === 1 ? 'file' : 'files'}
						</span>
						{#if f.counts.missing}<span
								title="Deleted from disk; still skipped unless you choose to re-download"
							>
								<b class="text-amber-300">{f.counts.missing}</b> deleted
							</span>{/if}
						{#if f.counts.archive_entries}<span>
								<b class="text-zinc-200">{f.counts.archive_entries}</b>
								archive {f.counts.archive_entries === 1 ? 'entry' : 'entries'}
							</span>{/if}
						{#if f.counts.unrecognised}
							<button class="link text-xs" onclick={() => toggleUnrecognised(f)}>
								{f.counts.unrecognised} unrecognised
							</button>
						{/if}
						{#if f.counts.legacy_entries}<span title="Archive entries no tool understands">
								{plural(f.counts.legacy_entries, 'legacy entry', 'legacy entries')}
							</span>{/if}
						{#if f.counts.forgotten}<span>{f.counts.forgotten} forgotten</span>{/if}
						<span class="ml-auto" title={formatDateTime(f.last_scan_at)}>
							{f.last_scan_at ? `scanned ${timeAgo(f.last_scan_at)}` : 'not scanned yet'}
						</span>
					</div>
					{#if f.last_scan_error}<p class="mt-1 text-xs text-red-400">{f.last_scan_error}</p>{/if}
					{#if unrecognised[f.id]}
						<div class="mt-2 rounded-md bg-zinc-950/60 p-2">
							<p class="mb-1 text-xs text-zinc-500">
								No item id could be read from these names, so they don't count for skipping:
							</p>
							<ul class="max-h-60 overflow-auto font-mono text-xs text-zinc-400">
								{#each unrecognised[f.id] as u (u.path)}
									<li class="flex gap-2">
										<span class="break-all">{u.path}</span>
										<span class="ml-auto shrink-0 text-zinc-600">{formatBytes(u.size)}</span>
									</li>
								{/each}
							</ul>
						</div>
					{/if}
				</div>
			{/each}
		</div>
	{/if}
</section>

<AdoptDialog bind:open={adoptOpen} onadopted={adopted} />
