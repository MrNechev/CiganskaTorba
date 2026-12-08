<script lang="ts">
	import FolderField from './FolderField.svelte';
	import type { FolderRef, Param } from '#lib/types.ts';

	let {
		param,
		value = $bindable(),
		error = ''
	}: { param: Param; value: unknown; error?: string } = $props();

	const id = $derived(`p-${param.name}`);
	const label = $derived(param.label || param.name);

	function toggle(opt: string, checked: boolean) {
		const cur = Array.isArray(value) ? [...(value as string[])] : [];
		value = checked ? [...cur.filter((v) => v !== opt), opt] : cur.filter((v) => v !== opt);
	}
</script>

<div>
	{#if param.type === 'bool'}
		<label class="flex items-center gap-2 text-sm">
			<input {id} type="checkbox" class="rounded" bind:checked={value as boolean} />
			<span class="text-zinc-200">{label}</span>
		</label>
	{:else}
		<label class="label" for={id}>
			{label}{#if param.required}<span class="text-accent-400"> *</span>{/if}
		</label>
		{#if param.type === 'text' || param.type === 'urls'}
			<textarea
				{id}
				class="input font-mono text-xs"
				rows={param.type === 'urls' ? 4 : 6}
				placeholder={param.placeholder}
				bind:value={value as string}></textarea>
		{:else if param.type === 'int'}
			<input
				{id}
				type="number"
				class="input"
				min={param.min}
				max={param.max}
				placeholder={param.placeholder}
				bind:value={value as number}
			/>
		{:else if param.type === 'select'}
			<select {id} class="input" bind:value>
				{#if !param.required}<option value="">—</option>{/if}
				{#each param.options ?? [] as o (o.value)}
					<option value={o.value}>{o.label}</option>
				{/each}
			</select>
		{:else if param.type === 'multiselect'}
			<div class="flex flex-wrap gap-3">
				{#each param.options ?? [] as o (o.value)}
					<label class="flex items-center gap-1.5 text-sm">
						<input
							type="checkbox"
							class="rounded"
							checked={Array.isArray(value) && (value as string[]).includes(o.value)}
							onchange={(e) => toggle(o.value, (e.target as HTMLInputElement).checked)}
						/>
						{o.label}
					</label>
				{/each}
			</div>
		{:else if param.type === 'folder'}
			<FolderField {id} bind:value={value as FolderRef | null} />
		{:else}
			<input
				{id}
				type={param.type === 'url' ? 'url' : 'text'}
				class="input {param.type === 'args' ? 'font-mono text-xs' : ''}"
				placeholder={param.placeholder}
				bind:value={value as string}
			/>
		{/if}
	{/if}
	{#if param.help}<p class="help">{param.help}</p>{/if}
	{#if error}<p class="mt-1 text-xs text-red-400">{error}</p>{/if}
</div>
