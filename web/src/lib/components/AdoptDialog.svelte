<script lang="ts">
	import { Archive, Check, CircleHelp } from '@lucide/svelte';
	import FolderField from './FolderField.svelte';
	import Modal from './Modal.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import type { AdoptPreview, AdoptResult, FolderRef } from '#lib/types.ts';

	let {
		open = $bindable(false),
		initial = null,
		onadopted
	}: {
		open?: boolean;
		initial?: FolderRef | null;
		onadopted?: (r: AdoptResult) => void;
	} = $props();

	let folder = $state<FolderRef | null>(null);
	let tool = $state('');
	let recursive = $state(true);
	let preview = $state<AdoptPreview | null>(null);
	let loading = $state(false);
	let busy = $state(false);
	let error = $state('');

	// Reset whenever the dialog opens.
	$effect(() => {
		if (open) {
			folder = initial;
			tool = '';
			recursive = true;
			preview = null;
			error = '';
		}
	});

	// Preview whenever the folder or the chosen tool changes.
	let seq = 0;
	$effect(() => {
		const f = folder;
		const t = tool;
		if (!open || !f) {
			preview = null;
			return;
		}
		const mine = ++seq;
		loading = true;
		error = '';
		api
			.post<AdoptPreview>('/library/adopt/preview', { root: f.root, rel: f.rel, tool: t })
			.then((p) => {
				if (mine === seq) preview = p;
			})
			.catch((e) => {
				if (mine === seq) {
					preview = null;
					error = errorMessage(e);
				}
			})
			.finally(() => {
				if (mine === seq) loading = false;
			});
	});

	async function adopt() {
		if (!folder || !preview) return;
		busy = true;
		error = '';
		try {
			const r = await api.post<AdoptResult>('/library/adopt', {
				root: folder.root,
				rel: folder.rel,
				tool: preview.tool,
				recursive
			});
			open = false;
			onadopted?.(r);
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}

	const mappable = $derived((preview?.archives ?? []).reduce((n, a) => n + a.mappable, 0));
</script>

<Modal bind:open title="Adopt a folder" size="lg">
	<div class="flex flex-col gap-4 text-sm">
		<p class="text-zinc-400">
			Index a folder the app does not know yet, such as an old collection, so its items count as
			downloaded. Nothing is moved or renamed. Files placed in a tool's output folder are picked up
			automatically and need no adopting.
		</p>
		<div>
			<span class="label">Folder</span>
			<FolderField bind:value={folder} clearable={false} />
		</div>

		{#if error}<p class="text-red-400">{error}</p>{/if}
		{#if loading && !preview}<p class="text-zinc-500">Looking at the files…</p>{/if}

		{#if preview}
			{#if preview.tools.length === 0}
				<p class="text-amber-300">No tool with library rules is installed.</p>
			{:else}
				<div>
					<label class="label" for="adopt-tool">Files were downloaded by</label>
					<select
						id="adopt-tool"
						class="input"
						value={preview.tool}
						onchange={(e) => (tool = e.currentTarget.value)}
					>
						{#each preview.tools as t (t.tool)}
							<option value={t.tool}>
								{t.title} ({t.platform}) · recognises {t.recognised} of {preview.total}
							</option>
						{/each}
					</select>
					<p class="help">
						Tools of the same platform recognise the same files. The choice matters for the
						"anywhere this tool downloaded to" scope and for future runs into this folder.
					</p>
				</div>

				<div class="grid grid-cols-3 gap-2 text-center">
					<div class="rounded-md bg-zinc-800/60 p-2">
						<div class="text-lg font-semibold">{preview.total}</div>
						<div class="text-xs text-zinc-500">files</div>
					</div>
					<div class="rounded-md bg-emerald-950/50 p-2">
						<div class="text-lg font-semibold text-emerald-300">{preview.recognised}</div>
						<div class="text-xs text-zinc-500">recognised</div>
					</div>
					<div class="rounded-md bg-zinc-800/60 p-2">
						<div class="text-lg font-semibold text-zinc-400">{preview.unrecognised}</div>
						<div class="text-xs text-zinc-500">without an item id</div>
					</div>
				</div>

				{#if preview.samples.length}
					<div>
						<h3 class="mb-1 flex items-center gap-1 font-medium text-zinc-300">
							<Check size={14} class="text-emerald-400" /> Recognised, for example
						</h3>
						<ul class="flex flex-col gap-0.5 font-mono text-xs">
							{#each preview.samples as s (s.path)}
								<li class="flex gap-2">
									<span class="truncate text-zinc-400">{s.path}</span>
									<span class="ml-auto shrink-0 text-emerald-300">
										{s.id}{#if s.part && s.part > 1}
											· {s.part}{/if}
									</span>
								</li>
							{/each}
						</ul>
					</div>
				{/if}
				{#if preview.unrecognised_samples.length}
					<div>
						<h3 class="mb-1 flex items-center gap-1 font-medium text-zinc-300">
							<CircleHelp size={14} class="text-zinc-500" /> Not recognised (indexed, but they don't count
							for skipping)
						</h3>
						<ul class="flex flex-col gap-0.5 font-mono text-xs text-zinc-500">
							{#each preview.unrecognised_samples as s (s.path)}<li class="truncate">
									{s.path}
								</li>{/each}
						</ul>
					</div>
				{/if}
				{#if preview.archives.length}
					<div>
						<h3 class="mb-1 flex items-center gap-1 font-medium text-zinc-300">
							<Archive size={14} class="text-accent-400" /> Downloader archives found
						</h3>
						<ul class="flex flex-col gap-0.5 text-xs">
							{#each preview.archives as a (a.path)}
								<li>
									<span class="font-mono text-zinc-400">{a.path}</span>
									<span class="text-zinc-500">
										({a.kind}): {a.entries} entries, {a.mappable} map to library items
									</span>
								</li>
							{/each}
						</ul>
						<p class="help">
							{mappable} archive entries will be imported, so those items count as downloaded even without
							their files. Entries no tool understands are kept as they are.
						</p>
					</div>
				{/if}
				<label class="flex items-center gap-2">
					<input type="checkbox" class="rounded" bind:checked={recursive} />
					Include sub-folders
				</label>
				{#if preview.existing_folder_id}
					<p class="text-amber-300">
						This folder is already in the library; adopting it again updates its tool.
					</p>
				{/if}
			{/if}
		{/if}
	</div>
	{#snippet footer()}
		<button class="btn" onclick={() => (open = false)}>Cancel</button>
		<button
			class="btn btn-primary"
			disabled={!preview || !preview.tool || busy || loading}
			onclick={adopt}
		>
			{busy ? 'Adopting…' : 'Adopt'}
		</button>
	{/snippet}
</Modal>
