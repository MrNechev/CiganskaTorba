import type { JobStatusEvent, Progress } from './types';

type Handler = (ev: { type: string; job_id: number; data: unknown }) => void;

const handlers = new Set<Handler>();
let es: EventSource | null = null;

function ensure() {
	if (es || typeof EventSource === 'undefined') return;
	es = new EventSource('/api/v1/events');
	for (const type of ['status', 'progress', 'warn', 'end']) {
		es.addEventListener(type, (e) => {
			const ev = JSON.parse((e as MessageEvent).data);
			for (const h of handlers) h(ev);
		});
	}
}

/** Subscribe to status/progress events of all jobs. Returns an unsubscribe function. */
export function onJobEvent(h: Handler): () => void {
	handlers.add(h);
	ensure();
	return () => {
		handlers.delete(h);
		if (handlers.size === 0) {
			es?.close();
			es = null;
		}
	};
}

export type { JobStatusEvent, Progress };
