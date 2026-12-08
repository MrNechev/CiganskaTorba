<script lang="ts">
	import { dismiss, toasts } from '#lib/toast.svelte.ts';

	const colors = {
		info: 'border-zinc-700 bg-zinc-800',
		success: 'border-emerald-700 bg-emerald-950',
		error: 'border-red-700 bg-red-950',
		warn: 'border-amber-700 bg-amber-950'
	};
</script>

<div class="fixed right-4 bottom-4 z-[60] flex w-80 flex-col gap-2">
	{#each toasts as t (t.id)}
		<button
			class="rounded-md border px-3 py-2 text-left text-sm shadow-lg {colors[t.kind]}"
			onclick={() => dismiss(t.id)}
		>
			{t.text}
		</button>
	{/each}
</div>
