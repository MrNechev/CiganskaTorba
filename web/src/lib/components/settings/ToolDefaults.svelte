<script lang="ts">
	import { Star } from '@lucide/svelte';
	import FolderField from '../FolderField.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { FolderRef, ToolSettings, ToolView } from '#lib/types.ts';

	let tools = $state<ToolView[]>([]);

	async function load() {
		try {
			tools = (await api.get<ToolView[]>('/tools')).filter((t) => t.valid);
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}
	$effect(() => {
		load();
	});

	async function save(t: ToolView, patch: Partial<ToolSettings>) {
		try {
			t.settings = await api.put<ToolSettings>(`/tools/${t.slug}/settings`, {
				...t.settings,
				...patch
			});
		} catch (e) {
			toast(errorMessage(e), 'error');
			await load();
		}
	}

	const scopes = [
		{ value: '', label: 'tool default' },
		{ value: 'folder', label: 'this folder tree' },
		{ value: 'tool', label: 'anywhere this tool downloaded' },
		{ value: 'platform', label: 'anywhere in the library' },
		{ value: 'off', label: 'off' }
	];
</script>

<section id="tools" class="card mt-4 p-4">
	<h2 class="h2 mb-1">Tool defaults</h2>
	<p class="mb-3 text-sm text-zinc-400">
		Pre-filled in each tool's run form. Pinned tools get a one-click button on the dashboard.
	</p>
	<div class="flex flex-col divide-y divide-zinc-800">
		{#each tools as t (t.slug)}
			<div class="grid items-center gap-2 py-2 text-sm md:grid-cols-[minmax(10rem,1fr)_2fr_12rem]">
				<div class="flex items-center gap-2">
					<button
						class="btn btn-ghost btn-sm {t.settings.pinned ? 'text-accent-400' : 'text-zinc-500'}"
						aria-label="{t.settings.pinned ? 'Unpin' : 'Pin'} {t.title}"
						aria-pressed={t.settings.pinned}
						onclick={() => save(t, { pinned: !t.settings.pinned })}
					>
						<Star size={14} fill={t.settings.pinned ? 'currentColor' : 'none'} />
					</button>
					<a class="link" href="/tools/{t.slug}">{t.title}</a>
				</div>
				{#if t.manifest?.output}
					<FolderField
						value={t.settings.default_out}
						requireWritable
						placeholder="Last used folder"
						onchange={(f: FolderRef | null) => save(t, { default_out: f })}
					/>
				{:else}
					<span class="text-xs text-zinc-600">no output folder</span>
				{/if}
				{#if t.manifest?.dedup && t.manifest?.library}
					<select
						class="input"
						aria-label="Skip already downloaded for {t.title}"
						value={t.settings.dedup_scope}
						onchange={(e) => save(t, { dedup_scope: e.currentTarget.value })}
					>
						{#each scopes as s (s.value)}
							<option value={s.value}>
								{s.value === '' ? `tool default (${t.default_scope})` : s.label}
							</option>
						{/each}
					</select>
				{:else}
					<span></span>
				{/if}
			</div>
		{/each}
	</div>
</section>
