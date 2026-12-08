<script lang="ts">
	import { onDestroy } from 'svelte';
	import { HardDrive, Library, Lock, Play, Star, TriangleAlert } from '@lucide/svelte';
	import { goto } from '$app/navigation';
	import StatusBadge from '#lib/components/StatusBadge.svelte';
	import JobTable from '#lib/components/JobTable.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import { formatBytes, timeAgo } from '#lib/format.ts';
	import { onJobEvent } from '#lib/events.svelte.ts';
	import type {
		JobStatusEvent,
		JobView,
		JobsPage,
		LibraryStats,
		Progress,
		Root,
		SecretView,
		ToolView
	} from '#lib/types.ts';

	let roots = $state<Root[]>([]);
	let active = $state<JobView[]>([]);
	let recent = $state<JobView[]>([]);
	let invalidTools = $state<ToolView[]>([]);
	let secretIssues = $state<SecretView[]>([]);
	let library = $state<LibraryStats | null>(null);
	let pinned = $state<{ tool: ToolView; last: JobView | null }[]>([]);

	async function loadPinned(tools: ToolView[]) {
		const list = tools.filter((t) => t.settings?.pinned && t.valid);
		pinned = await Promise.all(
			list.map(async (tool) => {
				const r = await api
					.get<JobsPage>(`/jobs?tool=${encodeURIComponent(tool.slug)}&per_page=1`)
					.catch(() => null);
				return { tool, last: r?.jobs[0] ?? null };
			})
		);
	}

	// One click: run the tool again with its last parameters, or open the
	// form when it has never run.
	async function quickRun(p: { tool: ToolView; last: JobView | null }) {
		if (!p.last) return goto(`/tools/${p.tool.slug}`);
		try {
			const j = await api.post<JobView>(`/jobs/${p.last.id}/rerun`);
			goto(`/jobs/${j.id}`);
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	async function loadJobs() {
		const [a, r] = await Promise.all([
			api.get<JobsPage>('/jobs?status=queued,running&per_page=50'),
			api.get<JobsPage>('/jobs?per_page=10')
		]);
		active = a.jobs;
		recent = r.jobs;
	}

	$effect(() => {
		api.get<{ roots: Root[] }>('/roots').then((r) => (roots = r.roots));
		api.get<ToolView[]>('/tools').then((t) => {
			invalidTools = t.filter((x) => !x.valid);
			loadPinned(t);
		});
		api
			.get<{ secrets: SecretView[] }>('/secrets')
			.then(
				(r) =>
					(secretIssues = r.secrets.filter(
						(s) =>
							s.status === 'expired' ||
							s.status === 'expiring' ||
							(s.status === 'missing' && s.used_by.some((u) => u.required))
					))
			)
			.catch(() => {});
		api
			.get<LibraryStats>('/library/stats')
			.then((s) => (library = s))
			.catch(() => {});
		loadJobs();
	});

	let reloadTimer: ReturnType<typeof setTimeout> | null = null;
	const off = onJobEvent((ev) => {
		if (ev.type === 'progress') {
			const p = ev.data as Progress;
			active = active.map((j) => (j.id === ev.job_id ? { ...j, progress: p } : j));
			return;
		}
		if (ev.type === 'status') {
			const s = ev.data as JobStatusEvent;
			const known = active.some((j) => j.id === s.id);
			active = active.map((j) => (j.id === s.id ? { ...j, status: s.status } : j));
			if (!known || s.status !== 'running') {
				if (reloadTimer) clearTimeout(reloadTimer);
				reloadTimer = setTimeout(loadJobs, 300);
			}
		}
	});
	onDestroy(off);
</script>

<svelte:head><title>Dashboard · CiganskaTorba</title></svelte:head>

<h1 class="h1 mb-4">Dashboard</h1>

{#if invalidTools.length || secretIssues.length}
	<section class="card mb-4 border-amber-900 p-4 text-sm">
		<h2 class="mb-1 flex items-center gap-1 font-medium text-amber-300">
			<TriangleAlert size={14} /> Warnings
		</h2>
		<ul class="list-inside list-disc text-zinc-400">
			{#each secretIssues as s (s.name)}
				<li>
					Secret <a class="link font-mono" href="/secrets#{s.name}">{s.name}</a>
					{#if s.status === 'missing'}
						is not set ({s.used_by.map((u) => u.title).join(', ')} need{s.used_by.length === 1
							? 's'
							: ''} it)
					{:else}
						{s.status === 'expired' ? 'expired' : 'expires'} on {new Date(
							s.expires_at!
						).toLocaleDateString()}: re-export the cookies
					{/if}
				</li>
			{/each}
			{#each invalidTools as t (t.slug)}
				<li><a class="link" href="/tools/{t.slug}">{t.slug}</a> is invalid: {t.error}</li>
			{/each}
		</ul>
	</section>
{/if}

{#if pinned.length}
	<section class="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
		{#each pinned as p (p.tool.slug)}
			<div class="card flex flex-col gap-2 p-3">
				<a
					class="flex items-center gap-1 font-medium hover:text-zinc-100"
					href="/tools/{p.tool.slug}"
				>
					<Star size={14} class="text-accent-400" fill="currentColor" />
					{p.tool.title}
				</a>
				<p class="flex min-h-5 items-center gap-1 text-xs text-zinc-500">
					{#if p.last}
						last run <StatusBadge status={p.last.status} />
						{timeAgo(p.last.created_at)}
					{:else}
						never run
					{/if}
				</p>
				<div class="mt-auto flex gap-2">
					<button class="btn btn-primary btn-sm" onclick={() => quickRun(p)}>
						<Play size={14} />
						{p.last ? 'Run again' : 'Run…'}
					</button>
					<a class="btn btn-sm" href="/tools/{p.tool.slug}">Form</a>
				</div>
			</div>
		{/each}
	</section>
{/if}

<div class="grid gap-4 lg:grid-cols-3">
	<section class="card p-4 lg:col-span-2">
		<h2 class="h2 mb-2">Running & queued</h2>
		{#if active.length}
			<JobTable jobs={active} compact />
		{:else}
			<p class="text-sm text-zinc-500">
				Nothing running. <a class="link" href="/tools">Run a tool</a>.
			</p>
		{/if}
	</section>
	<section class="card p-4">
		<h2 class="h2 mb-3">Roots</h2>
		<ul class="flex flex-col gap-2">
			{#each roots as r (r.name)}
				<li class="flex items-center gap-2 text-sm">
					<HardDrive size={16} class="text-accent-400" />
					<span class="font-medium">{r.name}</span>
					<span class="truncate font-mono text-xs text-zinc-500">{r.path}</span>
					{#if !r.writable}<Lock size={12} class="ml-auto text-zinc-500" />{/if}
				</li>
			{:else}
				<li class="text-sm text-zinc-500">No roots mounted under /data.</li>
			{/each}
		</ul>
		{#if library}
			<h2 class="h2 mt-5 mb-2">Library</h2>
			<a class="flex items-start gap-2 text-sm hover:text-zinc-100" href="/library">
				<Library size={16} class="mt-0.5 text-accent-400" />
				<span>
					<span class="font-medium">{library.items.toLocaleString()} items</span>
					<span class="text-zinc-500">
						in {library.folders} folder{library.folders === 1 ? '' : 's'} · {library.files.toLocaleString()}
						files, {formatBytes(library.bytes)}
					</span>
					{#if Object.keys(library.by_platform).length}
						<span class="block text-xs text-zinc-500">
							{Object.entries(library.by_platform)
								.map(([p, n]) => `${n.toLocaleString()} ${p}`)
								.join(' · ')}
						</span>
					{/if}
				</span>
			</a>
		{/if}
	</section>
	<section class="card p-4 lg:col-span-3">
		<div class="mb-2 flex items-center">
			<h2 class="h2 mr-auto">Recent jobs</h2>
			<a class="link text-sm" href="/jobs">All history →</a>
		</div>
		<JobTable jobs={recent} />
	</section>
</div>
