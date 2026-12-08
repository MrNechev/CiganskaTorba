import { describe, expect, it } from 'vitest';
import {
	addParam,
	freeParamName,
	hasRichOptions,
	moveParam,
	parseManifest,
	removeParam,
	setField
} from './manifestDoc';

const src = `schema: 1
slug: demo # keep me
title: Demo
entrypoint: run.sh
# The inputs
params:
  - name: url
    type: url
  - { name: mode, type: select, options: [a, b] }
  - name: fmt
    type: select
    options:
      - { value: x, label: X }
`;

describe('manifestDoc', () => {
	it('parses and reports errors', () => {
		expect(parseManifest(src).data.title).toBe('Demo');
		expect(parseManifest('a: [').error).not.toBe('');
		expect(parseManifest('- 1').error).toMatch(/mapping/);
	});

	it('sets and removes fields, keeping comments', () => {
		let t = setField(src, ['title'], 'New');
		expect(t).toContain('title: New');
		expect(t).toContain('# keep me');
		expect(t).toContain('# The inputs');
		t = setField(t, ['output', 'required'], true);
		expect(parseManifest(t).data.output).toEqual({ required: true });
		t = setField(t, ['output', 'required'], false);
		expect(parseManifest(t).data.output).toEqual({});
		t = setField(t, ['params', 0, 'label'], 'Link');
		expect((parseManifest(t).data.params as { label?: string }[])[0].label).toBe('Link');
		expect(setField('a: [', ['x'], 1)).toBe('a: [');
	});

	it('adds, moves and removes params', () => {
		const data = parseManifest(src).data;
		expect(freeParamName(data)).toBe('new_param');
		let t = addParam(src, 'new_param');
		let names = (parseManifest(t).data.params as { name: string }[]).map((p) => p.name);
		expect(names).toEqual(['url', 'mode', 'fmt', 'new_param']);
		t = moveParam(t, 3, -3);
		names = (parseManifest(t).data.params as { name: string }[]).map((p) => p.name);
		expect(names).toEqual(['new_param', 'url', 'mode', 'fmt']);
		expect(moveParam(t, 0, -1)).toBe(t);
		t = removeParam(t, 0);
		names = (parseManifest(t).data.params as { name: string }[]).map((p) => p.name);
		expect(names).toEqual(['url', 'mode', 'fmt']);
		expect(parseManifest(addParam('slug: x\n', 'p')).data.params).toEqual([
			{ name: 'p', type: 'string', label: '' }
		]);
	});

	it('detects rich options', () => {
		expect(hasRichOptions(src, 1)).toBe(false);
		expect(hasRichOptions(src, 2)).toBe(true);
	});
});
