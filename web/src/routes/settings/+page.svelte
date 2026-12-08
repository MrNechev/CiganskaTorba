<script lang="ts">
	import { Copy, KeyRound, Plus, Star, Trash2 } from '@lucide/svelte';
	import FolderPicker from '#lib/components/FolderPicker.svelte';
	import ToolDefaults from '#lib/components/settings/ToolDefaults.svelte';
	import ToolboxSettings from '#lib/components/settings/ToolboxSettings.svelte';
	import WebhookSettings from '#lib/components/settings/WebhookSettings.svelte';
	import { api, errorMessage } from '#lib/api.ts';
	import { displayPath } from '#lib/paths.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import { formatDateTime, timeAgo } from '#lib/format.ts';
	import type { ApiToken, Bookmark } from '#lib/types.ts';

	let bookmarks = $state<Bookmark[]>([]);
	let pickerOpen = $state(false);

	async function load() {
		bookmarks = await api.get<Bookmark[]>('/bookmarks');
	}
	$effect(() => {
		load();
	});

	async function add(f: { root: string; rel: string }) {
		try {
			await api.post('/bookmarks', { root: f.root, rel: f.rel, label: '' });
			await load();
		} catch (e) {
			toast(errorMessage(e), 'error');
		}
	}

	async function rename(b: Bookmark, label: string) {
		if (!label.trim() || label === b.label) return;
		await api.post('/bookmarks', { root: b.root, rel: b.rel, label });
		await load();
	}

	let tokens = $state<ApiToken[]>([]);
	let tokenName = $state('');
	let newToken = $state<{ name: string; token: string } | null>(null);

	async function loadTokens() {
		tokens = (await api.get<{ tokens: ApiToken[] }>('/tokens')).tokens;
	}
	$effect(() => {
		loadTokens();
	});

	async function createToken(e: SubmitEvent) {
		e.preventDefault();
		try {
			const r = await api.post<{ token: string; info: ApiToken }>('/tokens', { name: tokenName });
			newToken = { name: r.info.name, token: r.token };
			tokenName = '';
			await loadTokens();
		} catch (err) {
			toast(errorMessage(err), 'error');
		}
	}

	async function revoke(t: ApiToken) {
		if (!confirm(`Revoke token "${t.name}"? Scripts using it will stop working.`)) return;
		await api.del(`/tokens/${t.id}`);
		if (newToken?.name === t.name) newToken = null;
		await loadTokens();
	}

	async function copy(text: string) {
		try {
			await navigator.clipboard.writeText(text);
			toast('Copied', 'success');
		} catch {
			toast('Copy failed: select the token and copy it by hand', 'error');
		}
	}

	async function remove(b: Bookmark) {
		await api.del(`/bookmarks/${b.id}`);
		await load();
	}
</script>

<svelte:head><title>Settings · CiganskaTorba</title></svelte:head>

<h1 class="h1 mb-4">Settings</h1>

<section class="card p-4">
	<div class="mb-3 flex items-center justify-between">
		<h2 class="h2">Bookmarks</h2>
		<button class="btn btn-sm" onclick={() => (pickerOpen = true)}><Plus size={14} /> Add</button>
	</div>
	<ul class="divide-y divide-zinc-800">
		{#each bookmarks as b (b.id)}
			<li class="flex items-center gap-3 py-2 text-sm">
				<Star size={14} class="text-accent-400" />
				<input
					class="input max-w-48"
					value={b.label}
					onchange={(e) => rename(b, (e.target as HTMLInputElement).value)}
				/>
				<span class="truncate font-mono text-xs text-zinc-500">{displayPath(b)}</span>
				<button class="btn btn-ghost btn-sm ml-auto" onclick={() => remove(b)} aria-label="Delete">
					<Trash2 size={14} />
				</button>
			</li>
		{:else}
			<li class="py-2 text-sm text-zinc-500">No bookmarks yet.</li>
		{/each}
	</ul>
</section>

<section id="tokens" class="card mt-4 p-4">
	<h2 class="h2 mb-1">API tokens</h2>
	<p class="mb-3 text-sm text-zinc-400">
		Tokens let scripts on other computers update secrets, for example
		<code>contrib/push-cookies</code> (see the <a class="link" href="/secrets">Secrets</a> page). A token
		can only update secrets; it cannot run tools or read anything.
	</p>
	{#if newToken}
		<div class="mb-3 rounded border border-emerald-900 bg-emerald-950/40 p-3 text-sm">
			<p class="mb-2 text-emerald-200">
				Token <strong>{newToken.name}</strong> created. Copy it now: it is not shown again.
			</p>
			<div class="flex items-center gap-2">
				<code class="flex-1 rounded bg-zinc-950 px-2 py-1 font-mono text-xs break-all select-all">
					{newToken.token}
				</code>
				<button class="btn btn-sm" onclick={() => copy(newToken!.token)}>
					<Copy size={14} /> Copy
				</button>
			</div>
		</div>
	{/if}
	<form class="mb-3 flex gap-2" onsubmit={createToken}>
		<input
			class="input max-w-64"
			placeholder="Name, e.g. laptop"
			bind:value={tokenName}
			required
			maxlength="100"
		/>
		<button class="btn"><Plus size={14} /> Create token</button>
	</form>
	<ul class="divide-y divide-zinc-800">
		{#each tokens as t (t.id)}
			<li class="flex items-center gap-3 py-2 text-sm">
				<KeyRound size={14} class="text-accent-400" />
				<span class="font-medium">{t.name}</span>
				<span class="font-mono text-xs text-zinc-500">{t.prefix}…</span>
				<span class="text-xs text-zinc-500" title={formatDateTime(t.created_at)}>
					created {timeAgo(t.created_at)} · {t.last_used_at
						? `last used ${timeAgo(t.last_used_at)}`
						: 'never used'}
				</span>
				<button
					class="btn btn-ghost btn-sm ml-auto"
					onclick={() => revoke(t)}
					aria-label="Revoke {t.name}"
				>
					<Trash2 size={14} />
				</button>
			</li>
		{:else}
			<li class="py-2 text-sm text-zinc-500">No tokens.</li>
		{/each}
	</ul>
</section>

<ToolDefaults />
<ToolboxSettings />
<WebhookSettings />

<FolderPicker bind:open={pickerOpen} title="Bookmark a folder" onselect={add} />
