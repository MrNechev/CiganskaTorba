<script lang="ts">
	import './layout.css';
	import favicon from '#lib/assets/favicon.svg';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		CalendarClock,
		History,
		LayoutDashboard,
		Library,
		KeyRound,
		LogOut,
		Menu,
		Settings,
		Wrench
	} from '@lucide/svelte';
	import Toasts from '#lib/components/Toasts.svelte';
	import { api } from '#lib/api.ts';
	import { loadSession, session } from '#lib/session.svelte.ts';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
	let navOpen = $state(false);

	const nav = [
		{ href: '/', label: 'Dashboard', icon: LayoutDashboard },
		{ href: '/tools', label: 'Tools', icon: Wrench },
		{ href: '/jobs', label: 'History', icon: History },
		{ href: '/schedules', label: 'Schedules', icon: CalendarClock },
		{ href: '/library', label: 'Library', icon: Library },
		{ href: '/secrets', label: 'Secrets', icon: KeyRound },
		{ href: '/settings', label: 'Settings', icon: Settings }
	];

	const isLogin = $derived(page.url.pathname.startsWith('/login'));

	$effect(() => {
		if (isLogin || session.checked) return;
		loadSession().then((me) => {
			if (!me) goto(`/login?next=${encodeURIComponent(page.url.pathname + page.url.search)}`);
		});
	});

	function active(href: string) {
		const p = page.url.pathname;
		return href === '/' ? p === '/' : p === href || p.startsWith(href + '/');
	}

	async function logout() {
		await api.post('/auth/logout');
		session.me = null;
		session.checked = false;
		goto('/login');
	}
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
	<title>CiganskaTorba</title>
</svelte:head>

{#if isLogin}
	{@render children()}
{:else if session.me}
	<div class="flex min-h-screen">
		<aside
			class="fixed inset-y-0 left-0 z-30 flex w-56 flex-col border-r border-zinc-800 bg-zinc-950 transition-transform md:translate-x-0 {navOpen
				? 'translate-x-0'
				: '-translate-x-full'}"
		>
			<a href="/" class="flex items-center gap-2 px-4 py-4 text-lg font-semibold text-zinc-100">
				<img src={favicon} alt="" class="h-6 w-6" />
				CiganskaTorba
			</a>
			<nav class="flex flex-1 flex-col gap-0.5 px-2">
				{#each nav as item (item.href)}
					<a
						href={item.href}
						onclick={() => (navOpen = false)}
						class="flex items-center gap-2 rounded-md px-3 py-2 text-sm {active(item.href)
							? 'bg-zinc-800 text-zinc-100'
							: 'text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200'}"
					>
						<item.icon size={16} />
						{item.label}
					</a>
				{/each}
			</nav>
			<div class="border-t border-zinc-800 p-3 text-xs text-zinc-500">
				<div class="flex items-center justify-between">
					<span>{session.me.username}</span>
					<button class="btn btn-ghost btn-sm" onclick={logout} title="Log out">
						<LogOut size={14} />
					</button>
				</div>
				<div class="mt-1">v{session.me.version}</div>
			</div>
		</aside>
		{#if navOpen}
			<button
				class="fixed inset-0 z-20 bg-black/50 md:hidden"
				aria-label="Close menu"
				onclick={() => (navOpen = false)}
			></button>
		{/if}
		<div class="flex min-w-0 flex-1 flex-col md:pl-56">
			<header
				class="sticky top-0 z-10 flex items-center gap-2 border-b border-zinc-800 bg-zinc-950/90 px-4 py-2 backdrop-blur md:hidden"
			>
				<button class="btn btn-ghost btn-sm" onclick={() => (navOpen = true)} aria-label="Menu">
					<Menu size={18} />
				</button>
				<span class="font-semibold">CiganskaTorba</span>
			</header>
			<main class="mx-auto w-full max-w-7xl flex-1 p-4 md:p-6">
				{@render children()}
			</main>
		</div>
	</div>
{:else}
	<div class="flex min-h-screen items-center justify-center text-zinc-500">Loading…</div>
{/if}

<Toasts />
