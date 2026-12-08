<script lang="ts">
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		ArrowDown,
		ArrowUp,
		CircleCheck,
		CircleX,
		GitFork,
		Plus,
		Save,
		Trash2
	} from '@lucide/svelte';
	import ForkDialog from '#lib/components/ForkDialog.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import {
		addParam,
		freeParamName,
		hasRichOptions,
		moveParam,
		parseManifest,
		removeParam,
		setField,
		type Path
	} from '#lib/manifestDoc.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { ToolDetail } from '#lib/types.ts';

	const slug = $derived(page.params.slug as string);
	const paramTypes = [
		'string',
		'text',
		'url',
		'urls',
		'int',
		'bool',
		'select',
		'multiselect',
		'folder',
		'args'
	];

	let detail = $state<ToolDetail | null>(null);
	let loadError = $state('');
	let saved = $state(''); // text as on disk
	let text = $state('');
	let tab = $state<'form' | 'yaml'>('form');
	let problems = $state<string[]>([]);
	let checking = $state(false);
	let saving = $state(false);
	let forkOpen = $state(false);

	async function load(s: string) {
		loadError = '';
		try {
			detail = await api.get<ToolDetail>(`/tools/${s}`);
			saved = text = detail.manifest_yaml;
		} catch (e) {
			loadError = errorMessage(e);
		}
	}
	$effect(() => {
		load(slug);
	});

	const readonly = $derived(!!detail?.tool.builtin);
	const parsed = $derived(parseManifest(text));
	const data = $derived(parsed.data);
	const params = $derived((data.params as Record<string, unknown>[] | undefined) ?? []);
	const output = $derived(data.output as { required?: boolean; subdir?: string } | undefined);
	const dirty = $derived(text !== saved);

	// Live validation on the server (the same checks as on load).
	let seq = 0;
	$effect(() => {
		const t = text;
		if (!detail) return;
		const mine = ++seq;
		checking = true;
		const timer = setTimeout(async () => {
			try {
				const r = await api.post<{ valid: boolean; problems: string[] }>('/tools/validate', {
					yaml: t
				});
				if (mine === seq) problems = r.problems;
			} catch (e) {
				if (mine === seq) problems = [errorMessage(e)];
			} finally {
				if (mine === seq) checking = false;
			}
		}, 350);
		return () => clearTimeout(timer);
	});

	function set(path: Path, value: unknown) {
		if (readonly) return;
		text = setField(text, path, value);
	}
	const str = (v: unknown) => (v === undefined || v === null ? '' : String(v));

	function setOptions(i: number, raw: string) {
		const list = raw
			.split(',')
			.map((s) => s.trim())
			.filter(Boolean);
		set(['params', i, 'options'], list);
	}

	function setDefault(i: number, type: string, raw: string | boolean) {
		let v: unknown = raw;
		if (type === 'int') v = raw === '' ? undefined : Number(raw);
		if (type === 'multiselect' && typeof raw === 'string')
			v = raw
				.split(',')
				.map((s) => s.trim())
				.filter(Boolean);
		set(['params', i, 'default'], v);
	}

	function defaultText(p: Record<string, unknown>): string {
		const d = p.default;
		return Array.isArray(d) ? d.join(', ') : str(d);
	}

	async function save() {
		saving = true;
		try {
			await api.put(`/tools/${slug}/manifest`, { yaml: text });
			saved = text;
			toast('Manifest saved', 'success');
		} catch (e) {
			const err = e as { problems?: string[] };
			toast(errorMessage(e), 'error');
			if (err.problems) problems = err.problems;
		} finally {
			saving = false;
		}
	}

	function onKey(e: KeyboardEvent) {
		if (e.key === 'Tab' && !e.shiftKey) {
			e.preventDefault();
			const el = e.currentTarget as HTMLTextAreaElement;
			const { selectionStart: a, selectionEnd: b } = el;
			text = text.slice(0, a) + '  ' + text.slice(b);
			requestAnimationFrame(() => el.setSelectionRange(a + 2, a + 2));
		}
		if ((e.ctrlKey || e.metaKey) && e.key === 's') {
			e.preventDefault();
			if (dirty && !problems.length && !readonly) save();
		}
	}

	beforeNavigate((nav) => {
		if (dirty && !readonly && !confirm('Discard unsaved changes to the manifest?')) nav.cancel();
	});
</script>

<svelte:head><title>Edit {detail?.tool.title ?? slug} · CiganskaTorba</title></svelte:head>

{#if loadError}
	<p class="text-red-400">{loadError}</p>
{:else if detail}
	<div class="mb-4 flex flex-wrap items-start gap-2">
		<div class="mr-auto">
			<p class="text-xs text-zinc-500">
				<a class="link" href="/tools">Tools</a> /
				<a class="link" href="/tools/{slug}">{detail.tool.title}</a> / manifest
			</p>
			<h1 class="h1">Edit {detail.tool.title}</h1>
		</div>
		{#if readonly}
			<button class="btn" onclick={() => (forkOpen = true)}>
				<GitFork size={14} /> Fork to edit
			</button>
		{:else}
			<button
				class="btn btn-primary"
				disabled={!dirty || problems.length > 0 || checking || saving}
				onclick={save}
			>
				<Save size={14} />
				{saving ? 'Saving…' : 'Save'}
			</button>
		{/if}
	</div>

	{#if readonly}
		<div class="card mb-4 p-3 text-sm text-zinc-400">
			Built-in tools are part of the image and can't be changed. <button
				class="link"
				onclick={() => (forkOpen = true)}
			>
				Fork it
			</button> to get an editable copy with its script and helper files.
		</div>
	{/if}

	<div class="mb-3 flex items-center gap-1 text-sm">
		<button
			class="btn btn-sm {tab === 'form' ? 'btn-primary' : 'btn-ghost'}"
			onclick={() => (tab = 'form')}
		>
			Form
		</button>
		<button
			class="btn btn-sm {tab === 'yaml' ? 'btn-primary' : 'btn-ghost'}"
			onclick={() => (tab = 'yaml')}
		>
			YAML
		</button>
		<span class="ml-auto flex items-center gap-1 text-xs">
			{#if checking}
				<span class="text-zinc-500">checking…</span>
			{:else if problems.length}
				<CircleX size={14} class="text-red-400" />
				<span class="text-red-300">
					{problems.length} problem{problems.length === 1 ? '' : 's'}
				</span>
			{:else}
				<CircleCheck size={14} class="text-emerald-400" />
				<span class="text-emerald-300">valid</span>
			{/if}
			{#if dirty && !readonly}<span class="text-amber-300">· unsaved</span>{/if}
		</span>
	</div>

	{#if problems.length}
		<ul class="card mb-3 list-inside list-disc border-red-900 p-3 text-sm text-red-300">
			{#each problems as p (p)}<li>{p}</li>{/each}
		</ul>
	{/if}

	{#if tab === 'yaml'}
		<textarea
			class="input min-h-[32rem] font-mono text-xs leading-5"
			spellcheck="false"
			{readonly}
			bind:value={text}
			onkeydown={onKey}
			aria-label="Manifest YAML"></textarea>
		<p class="help">
			Reference: <a
				class="link"
				href="https://github.com/MrNechev/CiganskaTorba/blob/main/docs/manifest-reference.md"
			>
				manifest-reference.md
			</a>. Ctrl+S saves.
		</p>
	{:else if parsed.error}
		<p class="card p-4 text-sm text-red-300">
			The YAML can't be parsed ({parsed.error}). Fix it in the YAML tab first.
		</p>
	{:else}
		<fieldset class="flex flex-col gap-4" disabled={readonly}>
			<section class="card grid gap-3 p-4 sm:grid-cols-2">
				<h2 class="h2 sm:col-span-2">General</h2>
				<div>
					<label class="label" for="m-title">Title</label>
					<input
						id="m-title"
						class="input"
						value={str(data.title)}
						onchange={(e) => set(['title'], e.currentTarget.value)}
					/>
				</div>
				<div>
					<label class="label" for="m-category">Category</label>
					<input
						id="m-category"
						class="input"
						value={str(data.category)}
						onchange={(e) => set(['category'], e.currentTarget.value)}
					/>
				</div>
				<div class="sm:col-span-2">
					<label class="label" for="m-desc">Description</label>
					<input
						id="m-desc"
						class="input"
						value={str(data.description)}
						onchange={(e) => set(['description'], e.currentTarget.value)}
					/>
				</div>
				<div class="sm:col-span-2">
					<label class="label" for="m-help">Help</label>
					<textarea
						id="m-help"
						class="input min-h-24"
						value={str(data.help)}
						onchange={(e) => set(['help'], e.currentTarget.value)}></textarea>
				</div>
				<div>
					<label class="label" for="m-lane">Lane</label>
					<input
						id="m-lane"
						class="input"
						placeholder={slug}
						value={str(data.lane)}
						onchange={(e) => set(['lane'], e.currentTarget.value)}
					/>
					<p class="help">Jobs in the same lane run one at a time.</p>
				</div>
				<div>
					<label class="label" for="m-timeout">Timeout</label>
					<input
						id="m-timeout"
						class="input"
						placeholder="e.g. 2h"
						value={str(data.timeout)}
						onchange={(e) => set(['timeout'], e.currentTarget.value)}
					/>
				</div>
				<div>
					<label class="label" for="m-icon">Icon</label>
					<input
						id="m-icon"
						class="input"
						value={str(data.icon)}
						onchange={(e) => set(['icon'], e.currentTarget.value)}
					/>
				</div>
				<label class="flex items-end gap-2 pb-2 text-sm">
					<input
						type="checkbox"
						class="rounded"
						checked={!!data.tty}
						onchange={(e) => set(['tty'], e.currentTarget.checked)}
					/>
					Run in a terminal (PTY)
				</label>
			</section>

			<section class="card grid gap-3 p-4 sm:grid-cols-2">
				<h2 class="h2 sm:col-span-2">Output folder</h2>
				<label class="flex items-center gap-2 text-sm">
					<input
						type="checkbox"
						class="rounded"
						checked={!!output}
						onchange={(e) =>
							set(['output'], e.currentTarget.checked ? { required: true } : undefined)}
					/>
					The tool writes files into an output folder
				</label>
				{#if output}
					<label class="flex items-center gap-2 text-sm">
						<input
							type="checkbox"
							class="rounded"
							checked={!!output.required}
							onchange={(e) => set(['output', 'required'], e.currentTarget.checked)}
						/>
						Required
					</label>
					<div class="sm:col-span-2">
						<label class="label" for="m-subdir">Sub-folder template</label>
						<input
							id="m-subdir"
							class="input font-mono text-xs"
							placeholder={'{{ .user }}'}
							value={str(output.subdir)}
							onchange={(e) => set(['output', 'subdir'], e.currentTarget.value)}
						/>
					</div>
				{/if}
			</section>

			<section class="card flex flex-col gap-3 p-4">
				<div class="flex items-center">
					<h2 class="h2 mr-auto">Parameters</h2>
					{#if !readonly}
						<button
							type="button"
							class="btn btn-sm"
							onclick={() => (text = addParam(text, freeParamName(data)))}
						>
							<Plus size={14} /> Add parameter
						</button>
					{/if}
				</div>
				{#each params as p, i (i)}
					{@const type = str(p.type) || 'string'}
					<div class="rounded-md border border-zinc-800 p-3">
						<div class="grid gap-3 sm:grid-cols-3">
							<div>
								<label class="label" for="p-name-{i}">Name</label>
								<input
									id="p-name-{i}"
									class="input font-mono text-xs"
									value={str(p.name)}
									onchange={(e) => set(['params', i, 'name'], e.currentTarget.value)}
								/>
							</div>
							<div>
								<label class="label" for="p-type-{i}">Type</label>
								<select
									id="p-type-{i}"
									class="input"
									value={type}
									onchange={(e) => set(['params', i, 'type'], e.currentTarget.value)}
								>
									{#each paramTypes as t (t)}<option value={t}>{t}</option>{/each}
								</select>
							</div>
							<div>
								<label class="label" for="p-label-{i}">Label</label>
								<input
									id="p-label-{i}"
									class="input"
									value={str(p.label)}
									onchange={(e) => set(['params', i, 'label'], e.currentTarget.value)}
								/>
							</div>
							<div class="sm:col-span-3">
								<label class="label" for="p-help-{i}">Help</label>
								<input
									id="p-help-{i}"
									class="input"
									value={str(p.help)}
									onchange={(e) => set(['params', i, 'help'], e.currentTarget.value)}
								/>
							</div>
							{#if type === 'select' || type === 'multiselect'}
								<div class="sm:col-span-2">
									<label class="label" for="p-opts-{i}">Options</label>
									{#if hasRichOptions(text, i)}
										<p class="help">Options with labels: edit them in the YAML tab.</p>
									{:else}
										<input
											id="p-opts-{i}"
											class="input"
											placeholder="a, b, c"
											value={((p.options as string[] | undefined) ?? []).join(', ')}
											onchange={(e) => setOptions(i, e.currentTarget.value)}
										/>
									{/if}
								</div>
							{/if}
							<div>
								<label class="label" for="p-def-{i}">Default</label>
								{#if type === 'bool'}
									<input
										id="p-def-{i}"
										type="checkbox"
										class="rounded"
										checked={!!p.default}
										onchange={(e) => setDefault(i, type, e.currentTarget.checked)}
									/>
								{:else}
									<input
										id="p-def-{i}"
										class="input"
										type={type === 'int' ? 'number' : 'text'}
										value={defaultText(p)}
										onchange={(e) => setDefault(i, type, e.currentTarget.value)}
									/>
								{/if}
							</div>
							{#if !['bool', 'select', 'multiselect', 'folder'].includes(type)}
								<div>
									<label class="label" for="p-ph-{i}">Placeholder</label>
									<input
										id="p-ph-{i}"
										class="input"
										value={str(p.placeholder)}
										onchange={(e) => set(['params', i, 'placeholder'], e.currentTarget.value)}
									/>
								</div>
							{/if}
							{#if ['string', 'url'].includes(type)}
								<div>
									<label class="label" for="p-pat-{i}">Pattern (regex)</label>
									<input
										id="p-pat-{i}"
										class="input font-mono text-xs"
										value={str(p.pattern)}
										onchange={(e) => set(['params', i, 'pattern'], e.currentTarget.value)}
									/>
								</div>
							{/if}
						</div>
						<div class="mt-2 flex flex-wrap items-center gap-4 text-sm">
							<label class="flex items-center gap-2">
								<input
									type="checkbox"
									class="rounded"
									checked={!!p.required}
									onchange={(e) => set(['params', i, 'required'], e.currentTarget.checked)}
								/>
								Required
							</label>
							<label class="flex items-center gap-2">
								<input
									type="checkbox"
									class="rounded"
									checked={!!p.advanced}
									onchange={(e) => set(['params', i, 'advanced'], e.currentTarget.checked)}
								/>
								Advanced (collapsed)
							</label>
							<span class="text-xs text-zinc-500">
								→ <code>$CT_PARAM_{str(p.name).toUpperCase()}</code>
							</span>
							{#if !readonly}
								<div class="ml-auto flex gap-1">
									<button
										type="button"
										class="btn btn-ghost btn-sm"
										aria-label="Move {str(p.name)} up"
										disabled={i === 0}
										onclick={() => (text = moveParam(text, i, -1))}
									>
										<ArrowUp size={14} />
									</button>
									<button
										type="button"
										class="btn btn-ghost btn-sm"
										aria-label="Move {str(p.name)} down"
										disabled={i === params.length - 1}
										onclick={() => (text = moveParam(text, i, 1))}
									>
										<ArrowDown size={14} />
									</button>
									<button
										type="button"
										class="btn btn-ghost btn-sm"
										aria-label="Remove {str(p.name)}"
										onclick={() => (text = removeParam(text, i))}
									>
										<Trash2 size={14} />
									</button>
								</div>
							{/if}
						</div>
					</div>
				{:else}
					<p class="text-sm text-zinc-500">No parameters.</p>
				{/each}
			</section>

			<p class="text-sm text-zinc-500">
				Secrets, library rules, dedup and resume are edited in the YAML tab.
			</p>
		</fieldset>
	{/if}

	<ForkDialog bind:open={forkOpen} tool={detail.tool} />
{/if}
