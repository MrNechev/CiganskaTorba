<script lang="ts">
	import { goto } from '$app/navigation';
	import { CalendarClock, Pencil, Play, SlidersHorizontal, Trash2 } from '@lucide/svelte';
	import ScheduleDialog from '#lib/components/ScheduleDialog.svelte';
	import StatusBadge from '#lib/components/StatusBadge.svelte';
	import { ApiError, api, errorMessage } from '#lib/api.ts';
	import { formatDateTime, timeAgo } from '#lib/format.ts';
	import { displayPath } from '#lib/paths.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { JobView, Schedule } from '#lib/types.ts';

	let list = $state<Schedule[] | null>(null);
	let editing = $state<Schedule | null>(null);
	let dialogOpen = $state(false);
	let dialogError = $state('');
	let busy = $state(false);

	async function load() {
		try {
			list = await api.get<Schedule[]>('/schedules');
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}
	$effect(() => {
		load();
	});

	async function toggle(s: Schedule) {
		try {
			await api.put(`/schedules/${s.id}/enabled`, { enabled: !s.enabled });
			await load();
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	async function runNow(s: Schedule) {
		try {
			const j = await api.post<JobView>(`/schedules/${s.id}/run`);
			goto(`/jobs/${j.id}`);
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	async function remove(s: Schedule) {
		if (!confirm(`Delete the schedule "${s.name}"? Its past jobs stay in the history.`)) return;
		try {
			await api.del(`/schedules/${s.id}`);
			await load();
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	function edit(s: Schedule) {
		editing = s;
		dialogError = '';
		dialogOpen = true;
	}

	async function save(v: { name: string; cron: string; enabled: boolean }) {
		if (!editing) return;
		busy = true;
		dialogError = '';
		try {
			await api.put(`/schedules/${editing.id}`, {
				...v,
				params: editing.params,
				out: editing.out,
				dedup_scope: editing.dedup_scope,
				options: editing.options
			});
			dialogOpen = false;
			await load();
		} catch (e) {
			dialogError =
				e instanceof ApiError && e.fields ? Object.values(e.fields).join('; ') : errorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Schedules · CiganskaTorba</title></svelte:head>

<h1 class="h1 mb-2">Schedules</h1>
<p class="mb-4 max-w-3xl text-sm text-zinc-400">
	Tools run on a timetable with saved parameters. To create one, fill in a tool's run form and click <b>
		Schedule…
	</b> instead of Run. Times are in the container's time zone; runs missed while the app was stopped are
	not made up.
</p>

{#if list && list.length === 0}
	<div class="card p-6 text-center text-sm text-zinc-400">
		<CalendarClock class="mx-auto mb-2 text-zinc-600" size={28} />
		No schedules yet. Open a <a class="link" href="/tools">tool</a>, fill in the form and click the
		<b>Schedule…</b> button.
	</div>
{:else if list}
	<div class="flex flex-col gap-2">
		{#each list as s (s.id)}
			<div class="card p-3 text-sm {s.enabled ? '' : 'opacity-70'}">
				<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
					<span class="font-medium">{s.name}</span>
					<a class="badge bg-zinc-800 text-zinc-300" href="/tools/{s.tool}">{s.tool_title}</a>
					<code class="text-xs text-zinc-400">{s.cron}</code>
					{#if !s.enabled}<span class="badge bg-zinc-800 text-zinc-500">paused</span>{/if}
					<div class="ml-auto flex items-center gap-1">
						<label class="mr-2 flex items-center gap-1 text-xs text-zinc-400">
							<input
								type="checkbox"
								class="rounded"
								checked={s.enabled}
								onchange={() => toggle(s)}
								aria-label="Enable {s.name}"
							/>
							enabled
						</label>
						<button class="btn btn-sm" onclick={() => runNow(s)}><Play size={14} /> Run now</button>
						<button class="btn btn-ghost btn-sm" onclick={() => edit(s)} title="Name and timing">
							<Pencil size={14} />
						</button>
						<a
							class="btn btn-ghost btn-sm"
							href="/tools/{s.tool}?schedule={s.id}"
							title="Edit parameters"
						>
							<SlidersHorizontal size={14} />
						</a>
						<button
							class="btn btn-ghost btn-sm"
							onclick={() => remove(s)}
							aria-label="Delete {s.name}"
						>
							<Trash2 size={14} />
						</button>
					</div>
				</div>
				<div class="mt-1 flex flex-wrap gap-x-4 text-xs text-zinc-400">
					{#if s.next_run_at}
						<span title={formatDateTime(s.next_run_at)}>next: {formatDateTime(s.next_run_at)}</span>
					{/if}
					{#if s.out}<span>→ <span class="font-mono">{displayPath(s.out)}</span></span>{/if}
					{#if s.last_run_job_id}
						<span class="flex items-center gap-1">
							last: <a class="link" href="/jobs/{s.last_run_job_id}">job #{s.last_run_job_id}</a>
							{#if s.last_run_status}<StatusBadge status={s.last_run_status} />{/if}
							{#if s.last_run_at}<span title={formatDateTime(s.last_run_at)}>
									{timeAgo(s.last_run_at)}
								</span>{/if}
						</span>
					{:else}
						<span>never run</span>
					{/if}
				</div>
				{#if s.last_error}<p class="mt-1 text-xs text-amber-300">{s.last_error}</p>{/if}
			</div>
		{/each}
	</div>
{/if}

{#if editing}
	<ScheduleDialog
		bind:open={dialogOpen}
		title="Edit {editing.name}"
		name={editing.name}
		cron={editing.cron}
		enabled={editing.enabled}
		error={dialogError}
		{busy}
		onsave={save}
	/>
{/if}
