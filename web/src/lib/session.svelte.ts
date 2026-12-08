import { api } from './api';
import type { Me } from './types';

export const session = $state<{ me: Me | null; checked: boolean }>({ me: null, checked: false });

export async function loadSession(): Promise<Me | null> {
	try {
		session.me = await api.get<Me>('/auth/me');
	} catch {
		session.me = null;
	}
	session.checked = true;
	return session.me;
}
