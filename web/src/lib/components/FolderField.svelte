<script lang="ts">
	import { FolderOpen, X } from '@lucide/svelte';
	import FolderPicker from './FolderPicker.svelte';
	import { displayPath } from '#lib/paths.ts';
	import type { FolderRef } from '#lib/types.ts';

	let {
		value = $bindable(null),
		requireWritable = false,
		placeholder = 'Choose a folder…',
		id = undefined,
		clearable = true
	}: {
		value?: FolderRef | null;
		requireWritable?: boolean;
		placeholder?: string;
		id?: string;
		clearable?: boolean;
	} = $props();

	let open = $state(false);
</script>

<div class="flex gap-2">
	<button
		{id}
		type="button"
		class="input flex items-center gap-2 text-left"
		onclick={() => (open = true)}
	>
		<FolderOpen size={14} class="shrink-0 text-accent-400" />
		{#if value}
			<span class="truncate font-mono text-xs">{displayPath(value)}</span>
		{:else}
			<span class="text-zinc-500">{placeholder}</span>
		{/if}
	</button>
	{#if value && clearable}
		<button type="button" class="btn btn-ghost" aria-label="Clear" onclick={() => (value = null)}>
			<X size={14} />
		</button>
	{/if}
</div>

<FolderPicker
	bind:open
	{value}
	{requireWritable}
	onselect={(f) => (value = { root: f.root, rel: f.rel })}
/>
