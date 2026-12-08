<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import favicon from '#lib/assets/favicon.svg';
	import { api, errorMessage } from '#lib/api.ts';
	import { loadSession } from '#lib/session.svelte.ts';

	let username = $state('');
	let password = $state('');
	let error = $state('');
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			await api.post('/auth/login', { username, password });
			await loadSession();
			const next = page.url.searchParams.get('next');
			goto(next && next.startsWith('/') && !next.startsWith('//') ? next : '/');
		} catch (err) {
			error = errorMessage(err);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Log in · CiganskaTorba</title></svelte:head>

<main class="flex min-h-screen items-center justify-center p-4">
	<form class="card w-full max-w-sm p-6" onsubmit={submit}>
		<div class="mb-6 flex items-center gap-2">
			<img src={favicon} alt="" class="h-8 w-8" />
			<h1 class="h1">CiganskaTorba</h1>
		</div>
		<label class="label" for="u">Username</label>
		<input id="u" class="input mb-3" autocomplete="username" bind:value={username} required />
		<label class="label" for="p">Password</label>
		<input
			id="p"
			class="input mb-4"
			type="password"
			autocomplete="current-password"
			bind:value={password}
			required
		/>
		{#if error}<p class="mb-3 text-sm text-red-400">{error}</p>{/if}
		<button class="btn btn-primary w-full" disabled={busy}>
			{busy ? 'Logging in…' : 'Log in'}
		</button>
	</form>
</main>
