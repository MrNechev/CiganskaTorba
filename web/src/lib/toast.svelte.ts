export type ToastKind = 'info' | 'success' | 'error' | 'warn';
export interface Toast {
	id: number;
	kind: ToastKind;
	text: string;
}

let next = 1;
export const toasts = $state<Toast[]>([]);

export function toast(text: string, kind: ToastKind = 'info', ms = 4000) {
	const id = next++;
	toasts.push({ id, kind, text });
	if (ms > 0) setTimeout(() => dismiss(id), ms);
}

export function dismiss(id: number) {
	const i = toasts.findIndex((t) => t.id === id);
	if (i >= 0) toasts.splice(i, 1);
}
