import { describe, expect, it } from 'vitest';
import { decorate } from './logdecor';

describe('decorate', () => {
	it('dims markers and highlights warnings at line start only', () => {
		const st = { lineStart: true };
		const out = decorate('hello\n::ct::file a.jpg\n::ct::warn slow down\nx ::ct::file b\n', st);
		expect(out).toBe(
			'hello\n\x1b[2m::ct::file a.jpg\x1b[22m\n\x1b[1;33m⚠ slow down\x1b[0m\nx ::ct::file b\n'
		);
		expect(st.lineStart).toBe(true);
	});
	it('keeps state across chunks', () => {
		const st = { lineStart: true };
		expect(decorate('partial', st)).toBe('partial');
		expect(st.lineStart).toBe(false);
		expect(decorate('::ct::file x\n', st)).toBe('::ct::file x\n');
	});
	it('keeps carriage returns for progress bars', () => {
		const st = { lineStart: true };
		expect(decorate('10%\r20%\r', st)).toBe('10%\r20%\r');
	});
});
