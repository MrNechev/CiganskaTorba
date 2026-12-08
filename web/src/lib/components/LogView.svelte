<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { Terminal } from '@xterm/xterm';
	import { FitAddon } from '@xterm/addon-fit';
	import '@xterm/xterm/css/xterm.css';
	import { Pause, Play, ArrowDownToLine } from '@lucide/svelte';
	import { decorate } from '#lib/logdecor.ts';
	import type { JobStatusEvent, Progress } from '#lib/types.ts';

	let {
		jobId,
		onstatus,
		onprogress,
		onfile
	}: {
		jobId: number;
		onstatus?: (s: JobStatusEvent) => void;
		onprogress?: (p: Progress) => void;
		onfile?: (f: { path: string; size: number }) => void;
	} = $props();

	let el: HTMLDivElement;
	let term: Terminal;
	let fit: FitAddon;
	let es: EventSource | null = null;
	let ro: ResizeObserver;
	let follow = $state(true);
	let paused = $state(false);
	let held: string[] = [];
	let connected = $state(false);
	const decorState = { lineStart: true };

	function write(text: string) {
		const out = decorate(text, decorState);
		if (paused) {
			held.push(out);
			return;
		}
		term.write(out, () => {
			if (follow) term.scrollToBottom();
		});
	}

	function togglePause() {
		paused = !paused;
		if (!paused) {
			const all = held.join('');
			held = [];
			term.write(all, () => follow && term.scrollToBottom());
		}
	}

	function connect() {
		es = new EventSource(`/api/v1/jobs/${jobId}/events`);
		es.onopen = () => (connected = true);
		es.addEventListener('log', (e) => {
			const c = JSON.parse((e as MessageEvent).data) as { o: number; d: string };
			write(c.d);
		});
		es.addEventListener('status', (e) => onstatus?.(JSON.parse((e as MessageEvent).data)));
		es.addEventListener('progress', (e) => onprogress?.(JSON.parse((e as MessageEvent).data)));
		es.addEventListener('file', (e) => onfile?.(JSON.parse((e as MessageEvent).data)));
		es.addEventListener('end', () => {
			es?.close();
			connected = false;
		});
		es.onerror = () => {
			connected = false; // EventSource reconnects by itself (with Last-Event-ID)
		};
	}

	onMount(() => {
		term = new Terminal({
			convertEol: true,
			disableStdin: true,
			cursorBlink: false,
			cursorStyle: 'bar',
			fontSize: 12.5,
			fontFamily: 'JetBrains Mono, ui-monospace, Menlo, monospace',
			scrollback: 50000,
			theme: { background: '#09090b', foreground: '#e4e4e7', cursor: '#09090b' }
		});
		fit = new FitAddon();
		term.loadAddon(fit);
		term.open(el);
		fit.fit();
		ro = new ResizeObserver(() => fit.fit());
		ro.observe(el);
		connect();
	});

	onDestroy(() => {
		es?.close();
		ro?.disconnect();
		term?.dispose();
	});
</script>

<div class="card overflow-hidden">
	<div class="flex items-center gap-2 border-b border-zinc-800 px-3 py-1.5 text-xs">
		<span class="text-zinc-400">Log</span>
		{#if connected}<span class="badge bg-sky-900/60 text-sky-200">live</span>{/if}
		<div class="ml-auto flex gap-1">
			<button
				class="btn btn-ghost btn-sm"
				onclick={togglePause}
				title={paused ? 'Resume' : 'Pause'}
			>
				{#if paused}<Play size={14} /> resume{:else}<Pause size={14} /> pause{/if}
			</button>
			<button
				class="btn btn-ghost btn-sm {follow ? 'text-accent-400' : ''}"
				onclick={() => {
					follow = !follow;
					if (follow) term.scrollToBottom();
				}}
				title="Follow output"
			>
				<ArrowDownToLine size={14} /> follow
			</button>
		</div>
	</div>
	<div class="h-[60vh] bg-[#09090b] p-2" bind:this={el}></div>
</div>
