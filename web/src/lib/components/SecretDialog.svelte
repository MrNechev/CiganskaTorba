<script lang="ts">
	import Modal from './Modal.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { SecretView } from '#lib/types.ts';

	let {
		open = $bindable(false),
		secret = null,
		onsaved
	}: {
		open?: boolean;
		/** The secret to replace; null creates a new one. */
		secret?: SecretView | null;
		onsaved?: (name: string, warnings: string[]) => void;
	} = $props();

	let name = $state('');
	let type = $state<'file' | 'value'>('file');
	let value = $state('');
	let fileName = $state('');
	let busy = $state(false);
	let error = $state('');

	$effect(() => {
		if (open) {
			name = secret?.name ?? '';
			type = secret?.type ?? 'file';
			value = '';
			fileName = '';
			error = '';
		}
	});

	async function onFile(e: Event) {
		const f = (e.target as HTMLInputElement).files?.[0];
		if (!f) return;
		if (f.size > 1024 * 1024) {
			error = 'Files are limited to 1 MiB.';
			return;
		}
		value = await f.text();
		fileName = f.name;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			const r = await api.put<{ warnings: string[] }>(`/secrets/${encodeURIComponent(name)}`, {
				type,
				value
			});
			open = false;
			toast(`Saved ${name}`, r.warnings.length ? 'warn' : 'success');
			onsaved?.(name, r.warnings);
		} catch (err) {
			error = errorMessage(err);
		} finally {
			busy = false;
		}
	}
</script>

<Modal bind:open title={secret ? `Replace ${secret.name}` : 'New secret'} size="lg">
	<form id="secret-form" class="flex flex-col gap-3" onsubmit={save}>
		{#if !secret}
			<div class="grid gap-3 sm:grid-cols-2">
				<div>
					<label class="label" for="sec-name">Name *</label>
					<input
						id="sec-name"
						class="input font-mono"
						bind:value={name}
						required
						pattern="[a-z][a-z0-9_]*"
						placeholder="my_api_key"
					/>
					<p class="help">Lowercase letters, digits and _. Tools refer to it by this name.</p>
				</div>
				<div>
					<label class="label" for="sec-type">Type</label>
					<select id="sec-type" class="input" bind:value={type}>
						<option value="file">File (e.g. cookies.txt)</option>
						<option value="value">Value (e.g. API key)</option>
					</select>
				</div>
			</div>
		{/if}
		{#if secret?.help}<p class="text-sm text-zinc-400">{secret.help}</p>{/if}
		{#if type === 'file'}
			<div>
				<label class="label" for="sec-file">Upload a file…</label>
				<input id="sec-file" type="file" class="text-sm text-zinc-400" onchange={onFile} />
				{#if fileName}<p class="help">Loaded {fileName}.</p>{/if}
			</div>
			<div>
				<label class="label" for="sec-value">…or paste it</label>
				<textarea
					id="sec-value"
					class="input h-48 font-mono text-xs"
					bind:value
					required
					spellcheck="false"
					autocomplete="off"
					placeholder="# Netscape HTTP Cookie File"></textarea>
			</div>
		{:else}
			<div>
				<label class="label" for="sec-val">Value *</label>
				<input
					id="sec-val"
					class="input font-mono"
					type="password"
					bind:value
					required
					autocomplete="off"
				/>
			</div>
		{/if}
		<p class="help">
			Stored encrypted. The value is never shown again; you can only replace or delete it.
		</p>
		{#if error}<p class="text-sm text-red-400">{error}</p>{/if}
	</form>
	{#snippet footer()}
		<button class="btn" type="button" onclick={() => (open = false)}>Cancel</button>
		<button class="btn btn-primary" form="secret-form" disabled={busy || !value.trim()}>
			Save
		</button>
	{/snippet}
</Modal>
