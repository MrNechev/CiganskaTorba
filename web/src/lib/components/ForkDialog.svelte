<script lang="ts">
	import { goto } from '$app/navigation';
	import Modal from './Modal.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { ToolView } from '#lib/types.ts';

	let { open = $bindable(false), tool }: { open?: boolean; tool: ToolView } = $props();

	let title = $state('');
	let busy = $state(false);
	let error = $state('');

	$effect(() => {
		if (open) {
			title = `${tool.title} (custom)`;
			error = '';
		}
	});

	async function fork(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			const t = await api.post<ToolView>(`/tools/${tool.slug}/fork`, { title });
			open = false;
			toast(`Created ${t.title}`, 'success');
			goto(`/tools/${t.slug}/edit`);
		} catch (err) {
			error = errorMessage(err);
		} finally {
			busy = false;
		}
	}
</script>

<Modal bind:open title="Fork {tool.title}">
	<form id="fork-form" class="flex flex-col gap-3 text-sm" onsubmit={fork}>
		<p class="text-zinc-400">
			Makes an editable copy of this tool (manifest, script and helper files) under a new name. The
			copy keeps the same lane{tool.platform ? ' and library rules' : ''}, so it shares rate limits{tool.platform
				? ' and already-downloaded items'
				: ''} with the original.
		</p>
		<div>
			<label class="label" for="fork-title">Title of the copy</label>
			<input id="fork-title" class="input" bind:value={title} required />
		</div>
		{#if error}<p class="text-red-400">{error}</p>{/if}
	</form>
	{#snippet footer()}
		<button class="btn" onclick={() => (open = false)}>Cancel</button>
		<button class="btn btn-primary" form="fork-form" disabled={busy || !title.trim()}>
			{busy ? 'Forking…' : 'Fork'}
		</button>
	{/snippet}
</Modal>
