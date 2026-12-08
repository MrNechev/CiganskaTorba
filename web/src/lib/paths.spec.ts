import { describe, expect, it } from 'vitest';
import { crumbs, displayPath, joinRel, parentRel } from './paths';

describe('paths', () => {
	it('joins', () => {
		expect(joinRel('', 'a')).toBe('a');
		expect(joinRel('a/', '/b')).toBe('a/b');
		expect(joinRel('a', '')).toBe('a');
	});
	it('parent', () => {
		expect(parentRel('a/b/c')).toBe('a/b');
		expect(parentRel('a')).toBe('');
	});
	it('display', () => {
		expect(displayPath({ root: 'array', rel: '' })).toBe('array');
		expect(displayPath({ root: 'array', rel: 'media/x' })).toBe('array/media/x');
	});
	it('crumbs', () => {
		expect(crumbs('a/b')).toEqual([
			{ name: 'a', rel: 'a' },
			{ name: 'b', rel: 'a/b' }
		]);
		expect(crumbs('')).toEqual([]);
	});
});
