<script lang="ts">
	import { page } from '$app/state';
	import { Clock, FileKey, KeyRound, Plus, Trash2, Upload } from '@lucide/svelte';
	import SecretDialog from '#lib/components/SecretDialog.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import { formatBytes, formatDateTime, timeAgo } from '#lib/format.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { SecretStatus, SecretView } from '#lib/types.ts';

	let list = $state<SecretView[] | null>(null);
	let dialogOpen = $state(false);
	let editing = $state<SecretView | null>(null);
	let lastWarnings = $state<{ name: string; warnings: string[] } | null>(null);
	const focus = $derived(page.url.hash.slice(1));

	async function load() {
		try {
			list = (await api.get<{ secrets: SecretView[] }>('/secrets')).secrets;
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}
	$effect(() => {
		load();
	});

	function edit(s: SecretView | null) {
		editing = s;
		dialogOpen = true;
	}

	async function remove(s: SecretView) {
		if (!confirm(`Delete secret "${s.name}"? Tools that need it will stop working.`)) return;
		try {
			await api.del(`/secrets/${encodeURIComponent(s.name)}`);
			await load();
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	const badge: Record<SecretStatus, string> = {
		missing: 'bg-zinc-800 text-zinc-400',
		ok: 'bg-emerald-950 text-emerald-300',
		expiring: 'bg-amber-950 text-amber-300',
		expired: 'bg-red-950 text-red-300'
	};
	const label: Record<SecretStatus, string> = {
		missing: 'not set',
		ok: 'set',
		expiring: 'expiring soon',
		expired: 'expired'
	};

	function expiryText(s: SecretView): string {
		if (!s.expires_at) return '';
		const d = new Date(s.expires_at);
		const days = Math.round((d.getTime() - Date.now()) / 86_400_000);
		const when = d.toLocaleDateString();
		return days < 0
			? `expired ${when}`
			: `expires ${when} (in ${days} day${days === 1 ? '' : 's'})`;
	}

	const origin = $derived(
		typeof location === 'undefined' ? 'https://torba.example.org' : location.origin
	);
</script>

<svelte:head><title>Secrets · CiganskaTorba</title></svelte:head>

<div class="mb-4 flex items-center gap-3">
	<h1 class="h1 mr-auto">Secrets</h1>
	<button class="btn" onclick={() => edit(null)}><Plus size={14} /> New secret</button>
</div>

<p class="mb-4 max-w-3xl text-sm text-zinc-400">
	Cookie files and API keys for tools, stored encrypted. Tools that declare a secret receive it as a
	private file or environment variable while they run; its values are masked in job logs.
</p>

{#if lastWarnings}
	<div class="card mb-4 border-amber-900 p-3 text-sm text-amber-200">
		<p class="font-medium">Saved {lastWarnings.name}, but:</p>
		<ul class="list-inside list-disc">
			{#each lastWarnings.warnings as w (w)}<li>{w}</li>{/each}
		</ul>
	</div>
{/if}

{#if list}
	<div class="grid gap-3 lg:grid-cols-2">
		{#each list as s (s.name)}
			<section
				id={s.name}
				class="card flex flex-col gap-2 p-4 {focus === s.name ? 'ring-2 ring-accent-500' : ''}"
			>
				<div class="flex items-center gap-2">
					{#if s.type === 'file'}<FileKey size={16} class="text-accent-400" />{:else}<KeyRound
							size={16}
							class="text-accent-400"
						/>{/if}
					<h2 class="font-mono text-sm font-medium">{s.name}</h2>
					<span class="badge {badge[s.status]}">{label[s.status]}</span>
					<div class="ml-auto flex gap-1">
						<button class="btn btn-sm" onclick={() => edit(s)}>
							<Upload size={14} />
							{s.set ? 'Replace' : 'Set'}
						</button>
						{#if s.set}
							<button
								class="btn btn-ghost btn-sm"
								aria-label="Delete {s.name}"
								onclick={() => remove(s)}
							>
								<Trash2 size={14} />
							</button>
						{/if}
					</div>
				</div>
				{#if s.help}<p class="text-sm text-zinc-400">{s.help}</p>{/if}
				{#if s.set}
					<dl class="grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 text-sm">
						{#if s.cookie_domains.length}
							<dt class="text-zinc-500">Cookies for</dt>
							<dd>{s.cookie_domains.join(', ')}</dd>
						{/if}
						{#if s.expires_at}
							<dt class="text-zinc-500">Login</dt>
							<dd class={s.status === 'ok' ? '' : 'text-amber-300'}>
								<Clock size={12} class="inline" />
								<span class="font-mono text-xs">{s.login_cookie}</span>
								{expiryText(s)}
							</dd>
						{/if}
						<dt class="text-zinc-500">Updated</dt>
						<dd title={formatDateTime(s.updated_at)}>
							{timeAgo(s.updated_at)}
							<span class="text-zinc-500">
								{s.updated_via === 'ui'
									? 'in the browser'
									: `with ${s.updated_via.replace('token:', 'token ')}`}
								· {formatBytes(s.size)}
							</span>
						</dd>
						<dt class="text-zinc-500">Last used</dt>
						<dd>
							{#if s.last_used_at}
								{timeAgo(s.last_used_at)}
								{#if s.last_used_job_id}by <a class="link" href="/jobs/{s.last_used_job_id}">
										job #{s.last_used_job_id}
									</a>{/if}
							{:else}<span class="text-zinc-500">never</span>{/if}
						</dd>
					</dl>
				{/if}
				{#if s.used_by.length}
					<p class="text-xs text-zinc-500">
						Used by
						{#each s.used_by as u, i (u.slug)}{i ? ', ' : ''}<a class="link" href="/tools/{u.slug}">
								{u.title}
							</a>{u.required ? '' : ' (optional)'}{/each}
					</p>
				{/if}
			</section>
		{:else}
			<p class="text-sm text-zinc-500">No secrets yet, and no tool declares one.</p>
		{/each}
	</div>

	<section class="card mt-6 p-4 text-sm">
		<h2 class="h2 mb-2">Keeping cookies fresh from your computer</h2>
		<p class="mb-2 text-zinc-400">
			<a
				class="link font-mono"
				href="https://github.com/MrNechev/CiganskaTorba/blob/main/contrib/push-cookies/push-cookies"
				target="_blank"
				rel="noreferrer"
			>
				push-cookies
			</a>
			exports a site's cookies from the browser you are logged in with (Firefox, Chrome, Chromium, Vivaldi,
			Brave, Edge) and uploads them here. Create an API token on the
			<a class="link" href="/settings#tokens">Settings</a> page first, then run on your computer:
		</p>
		<pre
			class="overflow-x-auto rounded bg-zinc-950 p-3 font-mono text-xs text-zinc-300">CT_TOKEN=ct_… push-cookies --browser firefox --domain instagram.com \
    --secret instagram_cookies --url {origin}</pre>
		<p class="mt-2 text-zinc-500">
			Details:
			<a
				class="link"
				href="https://github.com/MrNechev/CiganskaTorba/blob/main/docs/secrets-and-cookies.md"
				target="_blank"
				rel="noreferrer"
			>
				Secrets and cookies
			</a>.
		</p>
	</section>
{/if}

<SecretDialog
	bind:open={dialogOpen}
	secret={editing}
	onsaved={(name, w) => {
		lastWarnings = w.length ? { name, warnings: w } : null;
		load();
	}}
/>
