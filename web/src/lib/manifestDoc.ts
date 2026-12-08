// Comment-preserving edits of a tool.yaml for the manifest editor's form.
// The YAML text stays the source of truth: the form reads from the parsed
// document and every change is written back into the text.
import { isMap, isSeq, parseDocument, type Document } from 'yaml';

export type Path = (string | number)[];

export interface Parsed {
	doc: Document | null;
	data: Record<string, unknown>;
	error: string;
}

export function parseManifest(text: string): Parsed {
	const doc = parseDocument(text);
	if (doc.errors.length) {
		return { doc: null, data: {}, error: doc.errors[0].message };
	}
	const data = doc.toJS() ?? {};
	if (typeof data !== 'object' || Array.isArray(data)) {
		return { doc: null, data: {}, error: 'the manifest must be a YAML mapping' };
	}
	return { doc, data: data as Record<string, unknown>, error: '' };
}

function render(doc: Document): string {
	return doc.toString({ lineWidth: 0 });
}

function empty(v: unknown): boolean {
	return (
		v === undefined || v === null || v === '' || v === false || (Array.isArray(v) && v.length === 0)
	);
}

/** Sets (or, for an empty value, removes) the value at path. */
export function setField(text: string, path: Path, value: unknown): string {
	const doc = parseDocument(text);
	if (doc.errors.length) return text;
	if (empty(value)) {
		if (doc.hasIn(path)) doc.deleteIn(path);
	} else {
		doc.setIn(path, value);
	}
	return render(doc);
}

/** Appends a new string param and returns the new text. */
export function addParam(text: string, name: string): string {
	const doc = parseDocument(text);
	if (doc.errors.length) return text;
	const param = doc.createNode({ name, type: 'string', label: '' });
	const params = doc.get('params');
	if (isSeq(params)) {
		params.add(param);
	} else {
		doc.set('params', doc.createNode([{ name, type: 'string', label: '' }]));
	}
	return render(doc);
}

export function removeParam(text: string, index: number): string {
	const doc = parseDocument(text);
	const params = doc.get('params');
	if (doc.errors.length || !isSeq(params)) return text;
	params.items.splice(index, 1);
	return render(doc);
}

export function moveParam(text: string, index: number, delta: number): string {
	const doc = parseDocument(text);
	const params = doc.get('params');
	const to = index + delta;
	if (doc.errors.length || !isSeq(params) || to < 0 || to >= params.items.length) return text;
	const [item] = params.items.splice(index, 1);
	params.items.splice(to, 0, item);
	return render(doc);
}

/** True when a param's options include {value, label} mappings (YAML-only). */
export function hasRichOptions(text: string, index: number): boolean {
	const doc = parseDocument(text);
	const opts = doc.getIn(['params', index, 'options']);
	return isSeq(opts) && opts.items.some((o) => isMap(o));
}

/** Suggests a param name that is not taken yet. */
export function freeParamName(data: Record<string, unknown>): string {
	const names = new Set(
		((data.params as { name?: string }[] | undefined) ?? []).map((p) => p?.name)
	);
	for (let i = 1; ; i++) {
		const n = i === 1 ? 'new_param' : `new_param_${i}`;
		if (!names.has(n)) return n;
	}
}
