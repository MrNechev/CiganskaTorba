<script lang="ts">
	import Modal from './Modal.svelte';

	let {
		open = $bindable(false),
		title = 'Schedule',
		name: initialName = '',
		cron: initialCron = '0 3 * * *',
		enabled: initialEnabled = true,
		error = '',
		busy = false,
		onsave
	}: {
		open?: boolean;
		title?: string;
		name?: string;
		cron?: string;
		enabled?: boolean;
		error?: string;
		busy?: boolean;
		onsave: (v: { name: string; cron: string; enabled: boolean }) => void;
	} = $props();

	let name = $state('');
	let cron = $state('');
	let enabled = $state(true);

	$effect(() => {
		if (open) {
			name = initialName;
			cron = initialCron;
			enabled = initialEnabled;
		}
	});

	const presets = [
		{ label: 'Every hour', cron: '0 * * * *' },
		{ label: 'Every 6 hours', cron: '0 */6 * * *' },
		{ label: 'Daily at 03:00', cron: '0 3 * * *' },
		{ label: 'Mondays at 03:00', cron: '0 3 * * 1' },
		{ label: 'Monthly (1st, 03:00)', cron: '0 3 1 * *' }
	];

	function submit(e: SubmitEvent) {
		e.preventDefault();
		onsave({ name: name.trim(), cron: cron.trim(), enabled });
	}
</script>

<Modal bind:open {title}>
	<form id="schedule-form" class="flex flex-col gap-3 text-sm" onsubmit={submit}>
		<div>
			<label class="label" for="sch-name">Name</label>
			<input
				id="sch-name"
				class="input"
				bind:value={name}
				placeholder="e.g. Saved posts, nightly"
			/>
		</div>
		<div>
			<label class="label" for="sch-cron">When (cron)</label>
			<input id="sch-cron" class="input font-mono" bind:value={cron} required />
			<div class="mt-2 flex flex-wrap gap-1">
				{#each presets as p (p.cron)}
					<button
						type="button"
						class="btn btn-sm {cron === p.cron ? 'btn-primary' : ''}"
						onclick={() => (cron = p.cron)}
					>
						{p.label}
					</button>
				{/each}
			</div>
			<p class="help">
				Five fields: minute hour day-of-month month day-of-week, in the container's time zone (<code>
					TZ
				</code>). <code>@daily</code>, <code>@hourly</code> and <code>@every 6h</code> work too. A run
				is skipped while the previous one is still going.
			</p>
		</div>
		<label class="flex items-center gap-2">
			<input type="checkbox" class="rounded" bind:checked={enabled} /> Enabled
		</label>
		{#if error}<p class="text-red-400">{error}</p>{/if}
	</form>
	{#snippet footer()}
		<button class="btn" onclick={() => (open = false)}>Cancel</button>
		<button class="btn btn-primary" form="schedule-form" disabled={busy || !cron.trim()}>
			{busy ? 'Saving…' : 'Save schedule'}
		</button>
	{/snippet}
</Modal>
