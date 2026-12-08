import { describe, expect, it } from 'vitest';
import { apiValue, extractIDs, formValue, initialValue } from './params';

describe('params', () => {
	it('initial values', () => {
		expect(initialValue({ name: 'a', type: 'bool', default: true })).toBe(true);
		expect(initialValue({ name: 'a', type: 'multiselect', default: ['x'] })).toEqual(['x']);
		expect(initialValue({ name: 'a', type: 'urls', default: ['u1', 'u2'] })).toBe('u1\nu2');
		expect(initialValue({ name: 'a', type: 'string' })).toBe('');
	});
	it('form/api values', () => {
		expect(formValue({ name: 'u', type: 'urls' }, ['a', 'b'])).toBe('a\nb');
		expect(apiValue({ name: 'n', type: 'int' }, '42')).toBe(42);
		expect(apiValue({ name: 's', type: 'string' }, '')).toBeUndefined();
	});
	it('extracts ids with Go named groups', () => {
		const re = 'instagram\\.com/(?:[^/?#]+/)?(?:p|reel|reels|tv)/(?P<id>[A-Za-z0-9_-]+)';
		expect(
			extractIDs(
				re,
				'https://www.instagram.com/p/AAA111/?igsh=x\nhttps://instagram.com/reel/BBB222/ https://www.instagram.com/p/AAA111/'
			)
		).toEqual(['AAA111', 'BBB222']);
		expect(extractIDs('(', 'x')).toEqual([]);
	});
});
