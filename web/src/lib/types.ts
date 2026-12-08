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
