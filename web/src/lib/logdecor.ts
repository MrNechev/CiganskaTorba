/**
 * Decorates raw job output for the terminal: ::ct:: marker lines are dimmed,
 * ::ct::warn lines are highlighted. `state.lineStart` carries whether the
 * next chunk begins at the start of a line.
 */
export function decorate(chunk: string, state: { lineStart: boolean }): string {
	let out = '';
	const parts = chunk.split(/(\r\n|\n|\r)/);
	for (const part of parts) {
		if (part === '\n' || part === '\r\n' || part === '\r') {
			out += part;
			state.lineStart = true;
			continue;
		}
		if (part === '') continue;
		if (state.lineStart && part.startsWith('::ct::warn ')) {
			out += `\x1b[1;33m⚠ ${part.slice(11)}\x1b[0m`;
		} else if (state.lineStart && part.startsWith('::ct::')) {
			out += `\x1b[2m${part}\x1b[22m`;
		} else {
			out += part;
		}
		state.lineStart = false;
	}
	return out;
}
