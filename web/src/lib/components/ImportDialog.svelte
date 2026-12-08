<script lang="ts">
	import { goto } from '$app/navigation';
	import Modal from './Modal.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { ToolView } from '#lib/types.ts';

	let { open = $bindable(false) }: { open?: boolean } = $props();

	let name = $state('');
	let script = $state('');
	let category = $state('');
	let error = $state('');
	let busy = $state(false);

	async function onFile(e: Event) {
		const f = (e.target as HTMLInputElement).files?.[0];
		if (!f) return;
		script = await f.text();
		if (!name) name = f.name.replace(/\.(sh|bash|py|pl|rb|js)$/i, '');
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			const t = await api.post<ToolView>('/tools/import', { name, script, category });
			toast(`Imported ${t.title}`, 'success');
			open = false;
			name = script = category = '';
			goto(`/tools/${t.slug}`);
		} catch (err) {
			error = errorMessage(err);
		} finally {
			busy = false;
		}
	}
</script>

<Modal bind:open title="Import a script" size="lg">
	<form id="import-form" class="flex flex-col gap-3" onsubmit={submit}>
		<p class="text-sm text-zinc-400">
			Any language works as long as the first line is a shebang (<code>#!/usr/bin/env bash</code>,
			<code>#!/usr/bin/env python3</code> …). A leading comment block becomes the description. The script
			runs with the output folder as its working directory and gets the "Arguments" field as argv. You
			can add typed parameters later in the manifest editor.
		</p>
		<div class="grid gap-3 sm:grid-cols-2">
			<div>
				<label class="label" for="imp-name">Name *</label>
				<input id="imp-name" class="input" bind:value={name} required placeholder="HEIF to JPG" />
			</div>
			<div>
				<label class="label" for="imp-cat">Category</label>
				<input id="imp-cat" class="input" bind:value={category} placeholder="Imported" />
			</div>
		</div>
		<div>
			<label class="label" for="imp-file">Upload a file…</label>
			<input id="imp-file" type="file" class="text-sm text-zinc-400" onchange={onFile} />
		</div>
		<div>
			<label class="label" for="imp-script">…or paste the script *</label>
			<textarea
				id="imp-script"
				class="input font-mono text-xs"
				rows="14"
				bind:value={script}
				required
				spellcheck="false"
				placeholder={'#!/usr/bin/env bash\n# my-script - what it does\nset -euo pipefail\n...'}
			></textarea>
		</div>
		{#if error}<p class="text-sm text-red-400">{error}</p>{/if}
	</form>
	{#snippet footer()}
		<button class="btn" type="button" onclick={() => (open = false)}>Cancel</button>
		<button class="btn btn-primary" form="import-form" disabled={busy}>Import</button>
	{/snippet}
</Modal>
