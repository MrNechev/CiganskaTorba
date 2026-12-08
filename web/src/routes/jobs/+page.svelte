<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import JobTable from '#lib/components/JobTable.svelte';
	import { api, qs } from '#lib/api.ts';
	import type { JobsPage, ToolView } from '#lib/types.ts';

	let result = $state<JobsPage | null>(null);
	let toolsList = $state<ToolView[]>([]);
	const sp = $derived(page.url.searchParams);
	let tool = $state('');
	let status = $state('');
	let q = $state('');
	let from = $state('');
	let to = $state('');

	$effect(() => {
		api.get<ToolView[]>('/tools').then((t) => (toolsList = t));
	});

	$effect(() => {
		tool = sp.get('tool') ?? '';
		status = sp.get('status') ?? '';
		q = sp.get('q') ?? '';
		from = sp.get('from') ?? '';
		to = sp.get('to') ?? '';
		const p = sp.get('page') ?? '1';
		api
			.get<JobsPage>('/jobs' + qs({ tool, status, q, from, to, page: p, per_page: 25 }))
			.then((r) => (result = r));
	});

	function apply(pageNo = 1) {
		goto('/jobs' + qs({ tool, status, q, from, to, page: pageNo > 1 ? pageNo : undefined }));
	}

	const pages = $derived(result ? Math.max(1, Math.ceil(result.total / result.per_page)) : 1);
</script>

<svelte:head><title>History · CiganskaTorba</title></svelte:head>

<h1 class="h1 mb-4">History</h1>

<form
	class="card mb-4 grid gap-3 p-3 sm:grid-cols-2 lg:grid-cols-6"
	onsubmit={(e) => {
		e.preventDefault();
		apply();
	}}
>
	<input class="input lg:col-span-2" placeholder="Search parameters or file names" bind:value={q} />
	<select class="input" bind:value={tool} onchange={() => apply()}>
		<option value="">All tools</option>
		{#each toolsList as t (t.slug)}<option value={t.slug}>{t.title}</option>{/each}
	</select>
	<select class="input" bind:value={status} onchange={() => apply()}>
		<option value="">Any status</option>
		{#each ['queued', 'running', 'succeeded', 'failed', 'cancelled', 'stopped-resumable'] as s (s)}
			<option value={s}>{s}</option>
		{/each}
	</select>
	<input class="input" type="date" bind:value={from} onchange={() => apply()} title="From" />
	<input class="input" type="date" bind:value={to} onchange={() => apply()} title="To" />
</form>

{#if result}
	<div class="card p-3">
		<JobTable jobs={result.jobs} />
		<div class="mt-3 flex items-center gap-2 text-sm text-zinc-400">
			<span>{result.total} job{result.total === 1 ? '' : 's'}</span>
			<div class="ml-auto flex items-center gap-2">
				<button
					class="btn btn-sm"
					disabled={result.page <= 1}
					onclick={() => apply(result!.page - 1)}
				>
					Previous
				</button>
				<span>Page {result.page} / {pages}</span>
				<button
					class="btn btn-sm"
					disabled={result.page >= pages}
					onclick={() => apply(result!.page + 1)}
				>
					Next
				</button>
			</div>
		</div>
	</div>
{/if}
