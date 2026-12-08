import { describe, expect, it } from 'vitest';
import { formatBytes, formatDuration, paragraphs, plural } from './format';

describe('formatBytes', () => {
	it('formats sizes', () => {
		expect(formatBytes(0)).toBe('0 B');
		expect(formatBytes(1536)).toBe('1.5 KB');
		expect(formatBytes(5 * 1024 * 1024)).toBe('5.0 MB');
		expect(formatBytes(-1)).toBe('—');
	});
});

describe('formatDuration', () => {
	it('formats durations', () => {
		expect(formatDuration(5000)).toBe('5s');
		expect(formatDuration(65000)).toBe('1m 5s');
		expect(formatDuration(3723000)).toBe('1h 2m 3s');
	});
});

describe('paragraphs', () => {
	it('joins soft-wrapped lines and splits on blank lines', () => {
		expect(paragraphs('one\ntwo\n\nthree\n  \nfour\n')).toEqual(['one two', 'three', 'four']);
	});
	it('drops empty input', () => {
		expect(paragraphs('\n\n')).toEqual([]);
	});
});

describe('plural', () => {
	it('picks the form by count', () => {
		expect(plural(1, 'file')).toBe('1 file');
		expect(plural(0, 'file')).toBe('0 files');
		expect(plural(2, 'archive entry', 'archive entries')).toBe('2 archive entries');
	});
});
