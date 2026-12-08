<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onDestroy } from 'svelte';
	import { Download, FileText, Play, RotateCcw, Square, StepForward } from '@lucide/svelte';
	import LogView from '#lib/components/LogView.svelte';
	import ProgressBar from '#lib/components/ProgressBar.svelte';
	import StatusBadge from '#lib/components/StatusBadge.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import { formatBytes, formatDateTime, formatDuration, isActive } from '#lib/format.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { JobFile, JobView, SecretSpec, ToolDetail } from '#lib/types.ts';

	const id = $derived(Number(page.params.id));
	let job = $state<JobView | null>(null);
	let files = $state<JobFile[]>([]);
	let error = $state('');
	let toolSecrets = $state<SecretSpec[]>([]);
	let now = $state(Date.now());
	const tick = setInterval(() => (now = Date.now()), 1000);
	onDestroy(() => clearInterval(tick));

	async function load(jobId: number) {
		try {
			job = await api.get<JobView>(`/jobs/${jobId}`);
			files = await api.get<JobFile[]>(`/jobs/${jobId}/files`);
			api
				.get<ToolDetail>(`/tools/${job.tool}`)
				.then((d) => (toolSecrets = d.tool.manifest?.secrets ?? []))
				.catch(() => (toolSecrets = []));
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		load(id);
	});

	const duration = $derived.by(() => {
		if (!job?.started_at) return null;
		const end = job.finished_at ? new Date(job.finished_at).getTime() : now;
		return end - new Date(job.started_at).getTime();
	});

	async function act(path: string, label: string) {
		try {
			const j = await api.post<JobView>(`/jobs/${id}/${path}`);
			if (j.id !== id) goto(`/jobs/${j.id}`);
			else job = j;
		} catch (e) {
			toast(`${label}: ${errorMessage(e)}`, 'error');
		}
	}

	function paramText(v: unknown): string {
		if (v === null || v === undefined) return '';
		if (Array.isArray(v)) return v.join('\n');
		if (typeof v === 'object') {
			const f = v as { root?: string; rel?: string };
			if (f.root !== undefined) return f.rel ? `${f.root}/${f.rel}` : f.root;
			return JSON.stringify(v);
		}
		return String(v);
	}
</script>

<svelte:head><title>Job #{id} · CiganskaTorba</title></svelte:head>

{#if error}
	<p class="text-red-400">{error}</p>
{:else if job}
	<div class="mb-4 flex flex-wrap items-center gap-3">
		<div class="mr-auto">
			<p class="text-xs text-zinc-500"><a class="link" href="/jobs">History</a> / #{job.id}</p>
			<h1 class="h1 flex items-center gap-2">
				<a class="hover:underline" href="/tools/{job.tool}">{job.tool_title}</a>
				<StatusBadge status={job.status} />
			</h1>
		</div>
		{#if isActive(job.status)}
			<button class="btn btn-danger" onclick={() => act('cancel', 'Cancel')}>
				<Square size={14} /> Cancel
			</button>
		{/if}
		{#if job.resumable}
			<button class="btn btn-primary" onclick={() => act('resume', 'Resume')}>
				<StepForward size={14} /> Resume
			</button>
		{/if}
		{#if !isActive(job.status)}
			<button class="btn" onclick={() => act('rerun', 'Re-run')}>
				<RotateCcw size={14} /> Re-run
			</button>
		{/if}
		<a class="btn" href="/tools/{job.tool}?from={job.id}">
			<Play size={14} /> Run again with same params…
		</a>
	</div>

	{#if (job.status === 'stopped-resumable' || job.status === 'failed') && toolSecrets.length}
		<div class="card mb-4 border-amber-900 p-3 text-sm text-amber-200">
			{job.status === 'stopped-resumable'
				? 'The site stopped this run (rate limit or login challenge).'
				: 'If this failed because of a login problem,'}
			Check that
			{#each toolSecrets as s, i (s.name)}{i ? ', ' : ''}<a
					class="link font-mono"
					href="/secrets#{s.name}"
				>
					{s.name}
				</a>{/each}
			{toolSecrets.length === 1 ? 'is' : 'are'} still valid, re-export the cookies if needed, then
			{job.resumable ? 'Resume' : 'Re-run'}.
		</div>
	{/if}

	<div class="mb-4 grid gap-4 lg:grid-cols-3">
		<section class="card p-4 text-sm lg:col-span-2">
			<dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
				<dt class="text-zinc-500">Created</dt>
				<dd>{formatDateTime(job.created_at)} <span class="text-zinc-500">({job.trigger})</span></dd>
				<dt class="text-zinc-500">Duration</dt>
				<dd>{duration === null ? '—' : formatDuration(duration)}</dd>
				{#if job.exit_code !== null}<dt class="text-zinc-500">Exit code</dt>
					<dd class="font-mono">{job.exit_code}</dd>{/if}
				{#if job.error}<dt class="text-zinc-500">Error</dt>
					<dd class="text-red-300">{job.error}</dd>{/if}
				{#if job.out}<dt class="text-zinc-500">Output</dt>
					<dd class="font-mono text-xs break-all">{job.out.path}</dd>{/if}
				{#if job.dedup_scope !== 'off'}<dt class="text-zinc-500">Dedup</dt>
					<dd>
						{job.dedup_scope}{job.options.redownload_missing ? ', re-download missing' : ''}
					</dd>{/if}
				{#if job.parent_job_id}<dt class="text-zinc-500">From job</dt>
					<dd><a class="link" href="/jobs/{job.parent_job_id}">#{job.parent_job_id}</a></dd>{/if}
				{#if job.schedule_id}<dt class="text-zinc-500">Schedule</dt>
					<dd><a class="link" href="/schedules">#{job.schedule_id}</a></dd>{/if}
				{#if job.resume_token}<dt class="text-zinc-500">Resume token</dt>
					<dd class="font-mono text-xs break-all">{job.resume_token}</dd>{/if}
			</dl>
			{#if job.progress.total > 0}<div class="mt-3">
					<ProgressBar progress={job.progress} />
				</div>{/if}
		</section>
		<section class="card p-4 text-sm">
			<h2 class="h2 mb-2">Parameters</h2>
			<dl class="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
				{#each Object.entries(job.params ?? {}) as [k, v] (k)}
					<dt class="text-zinc-500">{k}</dt>
					<dd class="font-mono text-xs break-all whitespace-pre-wrap">{paramText(v)}</dd>
				{:else}
					<dd class="text-zinc-500">none</dd>
				{/each}
			</dl>
		</section>
	</div>

	{#key id}
		<LogView
			jobId={id}
			onstatus={(s) => {
				if (!job) return;
				const prev = job.status;
				job = { ...job, ...s, progress: job.progress, resumable: s.resumable };
				if (prev !== s.status && !isActive(s.status)) load(id);
			}}
			onprogress={(p) => job && (job = { ...job, progress: p })}
			onfile={(f) =>
				(files = [...files, { job_id: id, path: f.path, size: f.size, created_at: Date.now() }])}
		/>
	{/key}

	<div class="mt-2 flex gap-2">
		<a class="btn btn-sm" href="/api/v1/jobs/{id}/log" target="_blank">
			<FileText size={14} /> Raw log
		</a>
		<a class="btn btn-sm" href="/api/v1/jobs/{id}/log?download=1">
			<Download size={14} /> Download log
		</a>
	</div>

	<section class="card mt-4 p-4">
		<h2 class="h2 mb-2">Produced files ({files.length})</h2>
		{#if files.length}
			<ul class="max-h-80 overflow-auto font-mono text-xs">
				{#each files as f (f.path)}
					<li class="flex gap-3 border-b border-zinc-800/60 py-1">
						<span class="truncate">{f.path}</span>
						<span class="ml-auto shrink-0 text-zinc-500">{formatBytes(f.size)}</span>
					</li>
				{/each}
			</ul>
		{:else}
			<p class="text-sm text-zinc-500">None reported.</p>
		{/if}
	</section>
{/if}
