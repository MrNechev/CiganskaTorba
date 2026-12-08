<script lang="ts">
	import { Send } from '@lucide/svelte';
	import { ApiError, api, errorMessage } from '#lib/api.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { WebhookSettings } from '#lib/types.ts';

	let s = $state<WebhookSettings>({ url: '', events: 'all', format: 'json', base_url: '' });
	let fields = $state<Record<string, string>>({});
	let busy = $state(false);

	$effect(() => {
		api
			.get<WebhookSettings>('/settings/webhook')
			.then((w) => {
				s = w;
				if (!s.base_url && typeof location !== 'undefined') s.base_url = location.origin;
			})
			.catch((e) => toast(errorMessage(e), 'error'));
	});

	async function call(fn: () => Promise<unknown>, ok: string) {
		busy = true;
		fields = {};
		try {
			await fn();
			toast(ok, 'success');
		} catch (e) {
			if (e instanceof ApiError && e.fields) fields = e.fields;
			toast(errorMessage(e), 'error');
		} finally {
			busy = false;
		}
	}

	function save(e: SubmitEvent) {
		e.preventDefault();
		call(
			async () => {
				s = await api.put<WebhookSettings>('/settings/webhook', s);
			},
			s.url ? 'Webhook saved' : 'Webhook turned off'
		);
	}
</script>

<section id="webhook" class="card mt-4 p-4">
	<h2 class="h2 mb-1">Webhook</h2>
	<p class="mb-3 text-sm text-zinc-400">
		Called with a <code>POST</code> when a job finishes: a JSON body with a one-line
		<code>text</code> and the job, or just the text (works with ntfy and similar). Leave the URL empty
		to turn it off.
	</p>
	<form class="grid max-w-3xl gap-3 sm:grid-cols-2" onsubmit={save}>
		<div class="sm:col-span-2">
			<label class="label" for="wh-url">URL</label>
			<input
				id="wh-url"
				class="input"
				type="url"
				placeholder="https://ntfy.example.org/downloads"
				bind:value={s.url}
			/>
			{#if fields.url}<p class="mt-1 text-xs text-red-400">{fields.url}</p>{/if}
		</div>
		<div>
			<label class="label" for="wh-events">Send for</label>
			<select id="wh-events" class="input" bind:value={s.events}>
				<option value="all">every finished job</option>
				<option value="failures">failed and stopped jobs only</option>
			</select>
		</div>
		<div>
			<label class="label" for="wh-format">Body</label>
			<select id="wh-format" class="input" bind:value={s.format}>
				<option value="json">JSON</option>
				<option value="text">plain text</option>
			</select>
		</div>
		<div class="sm:col-span-2">
			<label class="label" for="wh-base">Link base URL</label>
			<input id="wh-base" class="input" type="url" bind:value={s.base_url} />
			<p class="help">Address of this app, used for the link to the job in notifications.</p>
			{#if fields.base_url}<p class="mt-1 text-xs text-red-400">{fields.base_url}</p>{/if}
		</div>
		<div class="flex gap-2 sm:col-span-2">
			<button class="btn btn-primary" disabled={busy}>Save</button>
			<button
				type="button"
				class="btn"
				disabled={busy || !s.url}
				onclick={() => call(() => api.post('/settings/webhook/test', s), 'Test notification sent')}
			>
				<Send size={14} /> Send a test
			</button>
		</div>
	</form>
</section>
