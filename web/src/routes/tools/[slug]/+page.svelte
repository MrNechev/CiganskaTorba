<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		CalendarClock,
		ChevronDown,
		ChevronRight,
		FileCode,
		GitFork,
		History,
		Play,
		Save,
		Star,
		Trash2,
		TriangleAlert
	} from '@lucide/svelte';
	import ForkDialog from '#lib/components/ForkDialog.svelte';
	import ScheduleDialog from '#lib/components/ScheduleDialog.svelte';
	import FolderField from '#lib/components/FolderField.svelte';
	import ParamField from '#lib/components/ParamField.svelte';
	import { ApiError, api, errorMessage } from '#lib/api.ts';
	import { formatDateTime, paragraphs } from '#lib/format.ts';
	import { apiValue, formValue, initialValue } from '#lib/params.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type {
		FolderRef,
		JobView,
		JobsPage,
		LibraryMatch,
		Param,
		PreflightResult,
		Schedule,
		ToolDetail,
		ToolSettings
	} from '#lib/types.ts';

	const slug = $derived(page.params.slug as string);

	let detail = $state<ToolDetail | null>(null);
	let values = $state<Record<string, unknown>>({});
	let out = $state<FolderRef | null>(null);
	let scope = $state('');
	let redownloadMissing = $state(false);
	let fields = $state<Record<string, string>>({});
	let formError = $state('');
	let busy = $state(false);
	let showAdvanced = $state(false);
	let showScript = $state(false);
	let loadError = $state('');
	let preflight = $state<PreflightResult | null>(null);
	let force = $state<string[]>([]);
	let settings = $state<ToolSettings>({ default_out: null, dedup_scope: '', pinned: false });
	let schedule = $state<Schedule | null>(null); // editing a schedule's parameters
	let forkOpen = $state(false);
	let scheduleOpen = $state(false);
	let scheduleError = $state('');

	const tool = $derived(detail?.tool);
	const m = $derived(tool?.manifest);
	const basic = $derived((m?.params ?? []).filter((p) => !p.advanced));
	const advanced = $derived((m?.params ?? []).filter((p) => p.advanced));
	const hasDedup = $derived(!!m?.dedup && !!m?.library);

	async function load(s: string) {
		loadError = '';
		try {
			detail = await api.get<ToolDetail>(`/tools/${s}`);
		} catch (e) {
			loadError = errorMessage(e);
			return;
		}
		const man = detail.tool.manifest;
		settings = detail.tool.settings;
		const v: Record<string, unknown> = {};
		for (const p of man?.params ?? []) v[p.name] = initialValue(p);
		scope = settings.dedup_scope || detail.tool.default_scope;
		schedule = null;
		redownloadMissing = false;
		// Pre-fill: a schedule being edited, or a previous job ("run again"),
		// otherwise the tool's saved default folder, otherwise the last run's.
		const from = page.url.searchParams.get('from');
		const sched = page.url.searchParams.get('schedule');
		let prevOut: FolderRef | null = null;
		if (sched) {
			schedule = await api.get<Schedule>(`/schedules/${sched}`).catch(() => null);
			if (schedule) {
				for (const p of man?.params ?? []) v[p.name] = formValue(p, schedule.params?.[p.name]);
				scope = schedule.dedup_scope || scope;
				redownloadMissing = !!schedule.options?.redownload_missing;
				prevOut = schedule.out;
			}
		} else if (from) {
			const prev = await api.get<JobView>(`/jobs/${from}`).catch(() => null);
			if (prev) {
				for (const p of man?.params ?? []) v[p.name] = formValue(p, prev.params?.[p.name]);
				scope = prev.dedup_scope || scope;
				if (prev.out) prevOut = { root: prev.out.root, rel: prev.out.base_rel };
			}
		} else if (settings.default_out) {
			prevOut = settings.default_out;
		} else {
			const last = await api.get<JobsPage>(`/jobs?tool=${s}&per_page=1`).catch(() => null);
			const prev = last?.jobs[0];
			if (prev?.out) prevOut = { root: prev.out.root, rel: prev.out.base_rel };
		}
		values = v;
		out = prevOut;
	}

	async function saveSettings(next: ToolSettings, msg: string) {
		try {
			settings = await api.put<ToolSettings>(`/tools/${slug}/settings`, next);
			toast(msg, 'success');
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	function saveDefaults() {
		saveSettings(
			{ ...settings, default_out: out, dedup_scope: hasDedup ? scope : '' },
			"Saved as this tool's defaults"
		);
	}

	function togglePin() {
		const pinned = !settings.pinned;
		saveSettings(
			{ ...settings, pinned },
			pinned ? 'Pinned to the dashboard' : 'Removed from the dashboard'
		);
	}

	function runRequest() {
		const knownIds = new Set(known.map((i) => i.id));
		return {
			params: apiParams(),
			out: m?.output ? out : null,
			dedup_scope: hasDedup ? scope : '',
			options: {
				redownload_missing: redownloadMissing,
				force: force.filter((id) => knownIds.has(id))
			}
		};
	}

	function showFieldErrors(err: unknown) {
		if (err instanceof ApiError && err.fields) {
			fields = err.fields;
			if (Object.keys(err.fields).some((k) => advanced.some((p) => p.name === k)))
				showAdvanced = true;
		}
		formError = errorMessage(err);
	}

	async function createSchedule(v: { name: string; cron: string; enabled: boolean }) {
		scheduleError = '';
		fields = {};
		busy = true;
		try {
			const req = runRequest();
			await api.post<Schedule>('/schedules', {
				...v,
				tool: slug,
				...req,
				options: { redownload_missing: redownloadMissing }
			});
			scheduleOpen = false;
			toast('Schedule created', 'success');
			goto('/schedules');
		} catch (err) {
			if (err instanceof ApiError && err.fields?.cron) scheduleError = err.fields.cron;
			else {
				scheduleOpen = false;
				showFieldErrors(err);
			}
		} finally {
			busy = false;
		}
	}

	async function updateSchedule() {
		if (!schedule) return;
		busy = true;
		fields = {};
		formError = '';
		try {
			await api.put<Schedule>(`/schedules/${schedule.id}`, {
				name: schedule.name,
				cron: schedule.cron,
				enabled: schedule.enabled,
				...runRequest(),
				options: { redownload_missing: redownloadMissing }
			});
			toast('Schedule saved', 'success');
			goto('/schedules');
		} catch (err) {
			showFieldErrors(err);
		} finally {
			busy = false;
		}
	}

	$effect(() => {
		load(slug);
	});

	function apiParams(): Record<string, unknown> {
		const params: Record<string, unknown> = {};
		for (const p of m?.params ?? []) {
			const v = apiValue(p, values[p.name]);
			if (v !== undefined) params[p.name] = v;
		}
		return params;
	}

	// Pre-flight: which of the URLs typed into the form are already in the
	// library (in the chosen dedup scope). Debounced; stale answers dropped.
	let preflightSeq = 0;
	$effect(() => {
		if (!tool?.has_url_id || !m) {
			preflight = null;
			return;
		}
		const body = {
			params: apiParams(),
			out: m.output ? out : null,
			dedup_scope: hasDedup ? scope : '',
			options: { redownload_missing: redownloadMissing }
		};
		const seq = ++preflightSeq;
		const timer = setTimeout(async () => {
			try {
				const r = await api.post<PreflightResult>(`/tools/${slug}/preflight`, body);
				if (seq === preflightSeq) preflight = r;
			} catch {
				// informational only
			}
		}, 400);
		return () => clearTimeout(timer);
	});
	const known = $derived((preflight?.items ?? []).filter((i) => i.matches.length > 0));

	function toggleForce(id: string, on: boolean) {
		force = on ? [...force, id] : force.filter((x) => x !== id);
	}

	function matchText(mt: LibraryMatch): string {
		const when = formatDateTime(mt.seen_at);
		if (mt.source === 'archive') return `${when} → recorded in the archive of ${mt.display}`;
		return `${when} → ${mt.display}${mt.state === 'missing' ? ' (deleted since)' : ''}`;
	}

	async function run(e: SubmitEvent) {
		e.preventDefault();
		if (!m) return;
		if (schedule) return updateSchedule();
		busy = true;
		fields = {};
		formError = '';
		try {
			const j = await api.post<JobView>('/jobs', { tool: slug, ...runRequest() });
			goto(`/jobs/${j.id}`);
		} catch (err) {
			showFieldErrors(err);
		} finally {
			busy = false;
		}
	}

	async function remove() {
		if (!tool || !confirm(`Delete the tool "${tool.title}" and its folder?`)) return;
		try {
			await api.del(`/tools/${tool.slug}`);
			toast('Tool deleted', 'success');
			goto('/tools');
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	const secretErrors = $derived(Object.entries(fields).filter(([k]) => k.startsWith('_secret_')));
</script>

<svelte:head><title>{tool?.title ?? slug} · CiganskaTorba</title></svelte:head>

{#if loadError}
	<p class="text-red-400">{loadError}</p>
{:else if tool}
	<div class="mb-4 flex flex-wrap items-start gap-2">
		<div class="mr-auto">
			<p class="text-xs text-zinc-500"><a class="link" href="/tools">Tools</a> / {tool.category}</p>
			<h1 class="h1">{tool.title}</h1>
			<p class="text-sm text-zinc-400">{tool.description}</p>
		</div>
		<div class="flex flex-wrap gap-1">
			<button
				class="btn btn-sm {settings.pinned ? 'text-accent-400' : ''}"
				onclick={togglePin}
				aria-pressed={settings.pinned}
				title={settings.pinned ? 'Unpin from the dashboard' : 'Pin to the dashboard'}
			>
				<Star size={14} fill={settings.pinned ? 'currentColor' : 'none'} />
				{settings.pinned ? 'Pinned' : 'Pin'}
			</button>
			<a class="btn btn-sm" href="/tools/{tool.slug}/edit">
				<FileCode size={14} />
				{tool.builtin ? 'View manifest' : 'Edit manifest'}
			</a>
			<button class="btn btn-sm" onclick={() => (forkOpen = true)}>
				<GitFork size={14} /> Fork
			</button>
			{#if !tool.builtin}
				<button class="btn btn-danger btn-sm" onclick={remove}><Trash2 size={14} /> Delete</button>
			{/if}
		</div>
	</div>

	{#if schedule}
		<div class="card mb-4 flex flex-wrap items-center gap-2 border-accent-600 p-3 text-sm">
			<CalendarClock size={16} class="text-accent-400" />
			<span>
				Editing the parameters of schedule <b>{schedule.name}</b>
				<code class="text-xs text-zinc-400">{schedule.cron}</code>. Saving doesn't start a run.
			</span>
			<a class="link ml-auto" href="/schedules">Back to schedules</a>
		</div>
	{/if}

	{#if !tool.valid}
		<div class="card mb-4 border-red-900 p-4 text-sm text-red-300">
			<p class="mb-1 flex items-center gap-1 font-medium">
				<TriangleAlert size={14} /> This tool is invalid and cannot run
			</p>
			<p class="font-mono text-xs whitespace-pre-wrap">{tool.error}</p>
		</div>
	{/if}

	<div class="grid gap-4 lg:grid-cols-3">
		<form class="card flex flex-col gap-4 p-4 lg:col-span-2" onsubmit={run}>
			{#each basic as p (p.name)}
				<ParamField param={p as Param} bind:value={values[p.name]} error={fields[p.name]} />
			{/each}

			{#if m?.output}
				<div>
					<span class="label">
						Output folder{#if m.output.required}<span class="text-accent-400"> *</span>{/if}
					</span>
					<FolderField bind:value={out} requireWritable placeholder="Choose where files go…" />
					{#if m.output.subdir}
						<p class="help">
							A sub-folder is added: <code class="text-zinc-400">{m.output.subdir}</code>
						</p>
					{/if}
					{#if fields._output}<p class="mt-1 text-xs text-red-400">{fields._output}</p>{/if}
					{#if !schedule && out && (out.root !== settings.default_out?.root || out.rel !== settings.default_out?.rel || (hasDedup && scope !== (settings.dedup_scope || tool.default_scope)))}
						<button type="button" class="link mt-1 text-xs" onclick={saveDefaults}>
							<Save size={12} class="inline" /> Save folder{hasDedup ? ' and skip setting' : ''} as this
							tool's default
						</button>
					{/if}
				</div>
			{/if}

			{#if hasDedup}
				<div class="grid gap-3 sm:grid-cols-2">
					<div>
						<label class="label" for="scope">Skip already downloaded</label>
						<select id="scope" class="input" bind:value={scope}>
							<option value="folder">in this folder tree</option>
							<option value="tool">anywhere this tool downloaded to</option>
							<option value="platform">anywhere in the library</option>
							<option value="off">off (download everything)</option>
						</select>
					</div>
					<label class="flex items-end gap-2 pb-2 text-sm">
						<input type="checkbox" class="rounded" bind:checked={redownloadMissing} />
						Re-download files I deleted
					</label>
				</div>
			{/if}

			{#if known.length && preflight}
				<div class="rounded-md border border-amber-900 bg-amber-950/30 p-3 text-sm">
					<p class="mb-1 flex items-center gap-1 font-medium text-amber-200">
						<History size={14} />
						{#if preflight.will_skip}
							Already downloaded: {known.length === 1 ? 'it' : 'these'} will be skipped
						{:else}
							Already downloaded (skipping is off, so {known.length === 1 ? 'it' : 'they'} will be downloaded
							again)
						{/if}
					</p>
					<ul class="flex flex-col gap-1.5">
						{#each known as it (it.id)}
							<li class="flex flex-wrap items-baseline gap-x-3">
								<span class="font-mono text-xs text-zinc-300">{it.id}</span>
								<span class="min-w-0 flex-1 text-xs break-all text-zinc-400">
									{matchText(it.matches[0])}{#if it.matches.length > 1}
										<span class="text-zinc-500"> (+{it.matches.length - 1} more)</span>{/if}
								</span>
								{#if preflight.will_skip}
									<label class="flex items-center gap-1 text-xs whitespace-nowrap">
										<input
											type="checkbox"
											class="rounded"
											checked={force.includes(it.id)}
											onchange={(e) => toggleForce(it.id, e.currentTarget.checked)}
										/>
										download anyway
									</label>
								{/if}
							</li>
						{/each}
					</ul>
				</div>
			{/if}

			{#if advanced.length}
				<div>
					<button
						type="button"
						class="flex items-center gap-1 text-sm text-zinc-400 hover:text-zinc-200"
						onclick={() => (showAdvanced = !showAdvanced)}
					>
						{#if showAdvanced}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
						Advanced
					</button>
					{#if showAdvanced}
						<div class="mt-3 flex flex-col gap-4">
							{#each advanced as p (p.name)}
								<ParamField param={p as Param} bind:value={values[p.name]} error={fields[p.name]} />
							{/each}
						</div>
					{/if}
				</div>
			{/if}

			{#each secretErrors as [k, msg] (k)}
				<p class="text-sm text-red-400">{msg} — <a class="link" href="/secrets">Secrets</a></p>
			{/each}
			{#if formError && !Object.keys(fields).length}<p class="text-sm text-red-400">
					{formError}
				</p>{/if}

			<div class="flex items-center gap-2">
				{#if schedule}
					<button class="btn btn-primary" disabled={busy || !tool.valid}>
						<Save size={14} />
						{busy ? 'Saving…' : 'Save schedule'}
					</button>
				{:else}
					<button class="btn btn-primary" disabled={busy || !tool.valid}>
						<Play size={14} />
						{busy ? 'Starting…' : 'Run'}
					</button>
					<button
						type="button"
						class="btn"
						disabled={busy || !tool.valid}
						onclick={() => {
							scheduleError = '';
							scheduleOpen = true;
						}}
					>
						<CalendarClock size={14} /> Schedule…
					</button>
				{/if}
			</div>
		</form>

		<aside class="flex flex-col gap-4">
			{#if m?.help}
				<section class="card p-4">
					<h2 class="h2 mb-2">About</h2>
					<div class="flex flex-col gap-2 text-sm text-zinc-400">
						{#each paragraphs(m.help) as para, i (i)}<p>{para}</p>{/each}
					</div>
				</section>
			{/if}
			<section class="card p-4 text-sm">
				<h2 class="h2 mb-2">Details</h2>
				<dl class="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-zinc-400">
					<dt>Slug</dt>
					<dd class="font-mono text-xs">{tool.slug}</dd>
					<dt>Source</dt>
					<dd>{tool.builtin ? 'built-in' : 'user tool'}</dd>
					<dt>Lane</dt>
					<dd>{tool.lane}</dd>
					{#if tool.platform}<dt>Library</dt>
						<dd>{tool.platform}</dd>{/if}
					{#if m?.timeout}<dt>Timeout</dt>
						<dd>{m.timeout}</dd>{/if}
					<dt>Version</dt>
					<dd class="font-mono text-xs">{tool.hash}</dd>
				</dl>
				{#if m?.secrets.length}
					<h3 class="mt-3 mb-1 font-medium text-zinc-300">Secrets</h3>
					<ul class="text-zinc-400">
						{#each m.secrets as s (s.name)}
							<li>
								<a class="link font-mono text-xs" href="/secrets">{s.name}</a>
								{s.required ? '(required)' : '(optional)'}
							</li>
						{/each}
					</ul>
				{/if}
				<div class="mt-3 flex flex-wrap gap-2">
					<a class="btn btn-sm" href="/jobs?tool={tool.slug}">History</a>
					{#if detail?.script}
						<button class="btn btn-sm" onclick={() => (showScript = !showScript)}>
							{showScript ? 'Hide' : 'View'} script
						</button>
					{/if}
				</div>
			</section>
			{#if showScript && detail}
				<pre
					class="card max-h-96 overflow-auto p-3 font-mono text-xs text-zinc-300">{detail.script}</pre>
			{/if}
		</aside>
	</div>
{/if}

{#if tool}
	<ForkDialog bind:open={forkOpen} {tool} />
	<ScheduleDialog
		bind:open={scheduleOpen}
		title="Schedule {tool.title}"
		name={tool.title}
		error={scheduleError}
		{busy}
		onsave={createSchedule}
	/>
{/if}
