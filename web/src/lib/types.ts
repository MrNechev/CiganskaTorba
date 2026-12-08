export interface Root {
	name: string;
	path: string;
	writable: boolean;
}

export interface Entry {
	name: string;
	dir: boolean;
	size: number;
	mtime: string;
	hidden: boolean;
	symlink?: boolean;
}

export interface Listing {
	root: string;
	rel: string;
	path: string;
	writable: boolean;
	entries: Entry[];
	files: number;
}

export interface Bookmark {
	id: number;
	root: string;
	rel: string;
	label: string;
}

/** A folder inside a root. */
export interface FolderRef {
	root: string;
	rel: string;
}

export interface Me {
	username: string;
	version: string;
	expires_at: string;
}

export interface Option {
	value: string;
	label: string;
}

export type ParamType =
	| 'string'
	| 'text'
	| 'url'
	| 'urls'
	| 'int'
	| 'bool'
	| 'select'
	| 'multiselect'
	| 'folder'
	| 'args';

export interface Param {
	name: string;
	type: ParamType;
	label?: string;
	help?: string;
	required?: boolean;
	default?: unknown;
	placeholder?: string;
	options?: Option[];
	pattern?: string;
	advanced?: boolean;
	min?: number;
	max?: number;
}

export interface SecretSpec {
	name: string;
	type: 'file' | 'value';
	required: boolean;
	help?: string;
}

export interface Manifest {
	schema: number;
	slug: string;
	title: string;
	description?: string;
	help?: string;
	category?: string;
	icon?: string;
	entrypoint: string;
	lane?: string;
	tty?: boolean;
	timeout?: string;
	secrets: SecretSpec[];
	params: Param[];
	output?: { required: boolean; subdir?: string };
	library?: {
		platform: string;
		filename_id: string;
		url_id?: string;
		part_default?: number;
		archive?: Record<string, string>;
	};
	dedup?: { default_scope: string; archives: string[] };
	resume?: { pattern?: string; param: string };
}

export interface ToolView {
	slug: string;
	builtin: boolean;
	valid: boolean;
	error?: string;
	hash: string;
	title: string;
	description: string;
	category: string;
	icon: string;
	lane: string;
	platform?: string;
	has_url_id: boolean;
	default_scope: string;
	resumable: boolean;
	settings: ToolSettings;
	manifest?: Manifest;
}

export interface ToolSettings {
	default_out: FolderRef | null;
	dedup_scope: string;
	pinned: boolean;
}

export interface ToolDetail {
	tool: ToolView;
	manifest_yaml: string;
	script: string;
}

export type JobStatus =
	'queued' | 'running' | 'succeeded' | 'failed' | 'cancelled' | 'stopped-resumable';

export interface Progress {
	done: number;
	total: number;
	label: string;
}

export interface JobView {
	id: number;
	tool: string;
	tool_title: string;
	tool_version: string;
	status: JobStatus;
	exit_code: number | null;
	error: string;
	created_at: string;
	started_at: string | null;
	finished_at: string | null;
	duration_ms: number | null;
	params: Record<string, unknown>;
	out: { root: string; base_rel: string; rel: string; path: string } | null;
	trigger: string;
	parent_job_id: number | null;
	schedule_id: number | null;
	dedup_scope: string;
	options: { redownload_missing?: boolean; force?: string[] };
	progress: Progress;
	resume_token: string;
	resumable: boolean;
	files: number;
	log_size: number;
}

export interface JobsPage {
	jobs: JobView[];
	total: number;
	page: number;
	per_page: number;
}

export interface JobFile {
	job_id: number;
	path: string;
	size: number;
	created_at: number;
}

export interface JobStatusEvent {
	id: number;
	tool: string;
	status: JobStatus;
	exit_code: number | null;
	error: string;
	started_at: string | null;
	finished_at: string | null;
	resumable: boolean;
}

export type SecretStatus = 'missing' | 'ok' | 'expiring' | 'expired';

export interface SecretView {
	name: string;
	type: 'file' | 'value';
	size: number;
	expires_at: string | null;
	login_cookie?: string;
	cookie_domains: string[];
	created_at: string;
	updated_at: string;
	updated_via: string;
	last_used_at: string | null;
	last_used_job_id: number | null;
	set: boolean;
	status: SecretStatus;
	help?: string;
	used_by: { slug: string; title: string; required: boolean }[];
}

export interface ApiToken {
	id: number;
	name: string;
	prefix: string;
	created_at: string;
	last_used_at: string | null;
}

export interface LibraryFolderCounts {
	present: number;
	missing: number;
	forgotten: number;
	unrecognised: number;
	archive_entries: number;
	legacy_entries: number;
}

export interface LibraryFolder {
	id: number;
	root: string;
	rel: string;
	tool: string;
	tool_title: string;
	platform: string;
	recursive: boolean;
	auto_linked: boolean;
	created_at: string;
	last_scan_at: string | null;
	last_scan_ms: number | null;
	last_scan_error: string;
	counts: LibraryFolderCounts;
}

export interface ScanResult {
	files: number;
	new: number;
	changed: number;
	missing: number;
	unrecognised: number;
	duration_ms: number;
}

export interface AdoptSample {
	path: string;
	id?: string;
	part?: number;
}

export interface AdoptToolMatch {
	tool: string;
	title: string;
	platform: string;
	recognised: number;
	samples: AdoptSample[];
}

export interface LegacyArchive {
	path: string;
	kind: 'yt-dlp' | 'gallery-dl';
	entries: number;
	mappable: number;
}

export interface AdoptPreview {
	root: string;
	rel: string;
	tool: string;
	total: number;
	recognised: number;
	unrecognised: number;
	samples: AdoptSample[];
	unrecognised_samples: AdoptSample[];
	tools: AdoptToolMatch[];
	archives: LegacyArchive[];
	existing_folder_id?: number;
}

export interface AdoptResult {
	folder: LibraryFolder;
	scan: ScanResult;
	archive_entries_imported: number;
	legacy_entries_stored: number;
}

export interface LibraryMatch {
	id: string;
	part: number;
	root: string;
	path: string;
	state: 'present' | 'missing';
	source: 'file' | 'archive';
	seen_at: string;
	job_id?: number;
	display: string;
}

export interface LibraryItemFile {
	part: number;
	root: string;
	path: string;
	display: string;
	state: string;
	source: 'file' | 'archive';
	size?: number;
	seen_at: string;
	job_id?: number;
}

export interface LibraryItem {
	platform: string;
	id: string;
	files: LibraryItemFile[];
}

export interface LibraryStats {
	folders: number;
	items: number;
	by_platform: Record<string, number>;
	files: number;
	missing: number;
	unrecognised: number;
	bytes: number;
}

export interface PreflightResult {
	supported: boolean;
	scope: string;
	will_skip: boolean;
	items: { url: string; id: string; matches: LibraryMatch[] }[];
}

export interface Schedule {
	id: number;
	name: string;
	tool: string;
	tool_title: string;
	cron: string;
	params: Record<string, unknown>;
	out: FolderRef | null;
	dedup_scope: string;
	options: { redownload_missing?: boolean; force?: string[] };
	enabled: boolean;
	created_at: string;
	updated_at: string;
	next_run_at: string | null;
	last_run_at: string | null;
	last_run_job_id: number | null;
	last_run_status?: JobStatus;
	last_error: string;
}

export interface ToolboxPackage {
	name: string;
	image: string;
	overlay: string;
	active: string;
	stale: boolean;
}

export interface ToolboxView {
	overlay_dir: string;
	overlay: boolean;
	packages: ToolboxPackage[];
	programs: { name: string; version: string }[];
	update_tool: string;
	last_update: JobView | null;
	updating: boolean;
}

export interface WebhookSettings {
	url: string;
	events: 'all' | 'failures';
	format: 'json' | 'text';
	base_url: string;
}
