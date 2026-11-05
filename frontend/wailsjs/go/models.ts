export namespace main {
	
	export class ConflictIndexEntry {
	    mode: string;
	    hash: string;
	    stage: number;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new ConflictIndexEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.hash = source["hash"];
	        this.stage = source["stage"];
	        this.path = source["path"];
	    }
	}
	export class Savepoint {
	    id: string;
	    label: string;
	    kind?: string;
	    isAuto: boolean;
	    expired: boolean;
	    timestamp: string;
	    displayTime: string;
	    headHash: string;
	    shortHead: string;
	    branch: string;
	    stashHash: string;
	    untrackedFiles: string[];
	    conflictFiles?: string[];
	    conflictEntries?: ConflictIndexEntry[];
	    snapshotDir?: string;
	
	    static createFrom(source: any = {}) {
	        return new Savepoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.kind = source["kind"];
	        this.isAuto = source["isAuto"];
	        this.expired = source["expired"];
	        this.timestamp = source["timestamp"];
	        this.displayTime = source["displayTime"];
	        this.headHash = source["headHash"];
	        this.shortHead = source["shortHead"];
	        this.branch = source["branch"];
	        this.stashHash = source["stashHash"];
	        this.untrackedFiles = source["untrackedFiles"];
	        this.conflictFiles = source["conflictFiles"];
	        this.conflictEntries = this.convertValues(source["conflictEntries"], ConflictIndexEntry);
	        this.snapshotDir = source["snapshotDir"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ActionResult {
	    success: boolean;
	    command: string;
	    commands?: string[];
	    message: string;
	    undoType?: string;
	    undoTarget?: string;
	    undoLabel?: string;
	    undoMessage?: string;
	    hasConflicts?: boolean;
	    conflictFiles?: string[];
	    reapplyFailed?: boolean;
	    appliedWithoutIndex?: boolean;
	    needsPull?: boolean;
	    diverged?: boolean;
	    originBranch?: string;
	    sessionExpired?: boolean;
	    savepoint?: Savepoint;
	
	    static createFrom(source: any = {}) {
	        return new ActionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.command = source["command"];
	        this.commands = source["commands"];
	        this.message = source["message"];
	        this.undoType = source["undoType"];
	        this.undoTarget = source["undoTarget"];
	        this.undoLabel = source["undoLabel"];
	        this.undoMessage = source["undoMessage"];
	        this.hasConflicts = source["hasConflicts"];
	        this.conflictFiles = source["conflictFiles"];
	        this.reapplyFailed = source["reapplyFailed"];
	        this.appliedWithoutIndex = source["appliedWithoutIndex"];
	        this.needsPull = source["needsPull"];
	        this.diverged = source["diverged"];
	        this.originBranch = source["originBranch"];
	        this.sessionExpired = source["sessionExpired"];
	        this.savepoint = this.convertValues(source["savepoint"], Savepoint);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AmendInfo {
	    hasHead: boolean;
	    headShort: string;
	    isPushed: boolean;
	    pushedUnknown: boolean;
	    pushedWarning: string;
	
	    static createFrom(source: any = {}) {
	        return new AmendInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasHead = source["hasHead"];
	        this.headShort = source["headShort"];
	        this.isPushed = source["isPushed"];
	        this.pushedUnknown = source["pushedUnknown"];
	        this.pushedWarning = source["pushedWarning"];
	    }
	}
	export class AppInfo {
	    version: string;
	    isDev: boolean;
	    liveMarker: string;
	    repoUrl: string;
	    gitUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.isDev = source["isDev"];
	        this.liveMarker = source["liveMarker"];
	        this.repoUrl = source["repoUrl"];
	        this.gitUrl = source["gitUrl"];
	    }
	}
	export class BlameLine {
	    hash: string;
	    shortHash: string;
	    author: string;
	    authorTime: number;
	    relativeTime: string;
	    summary: string;
	    origLine: number;
	    finalLine: number;
	    content: string;
	    isUncommitted: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BlameLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.shortHash = source["shortHash"];
	        this.author = source["author"];
	        this.authorTime = source["authorTime"];
	        this.relativeTime = source["relativeTime"];
	        this.summary = source["summary"];
	        this.origLine = source["origLine"];
	        this.finalLine = source["finalLine"];
	        this.content = source["content"];
	        this.isUncommitted = source["isUncommitted"];
	    }
	}
	export class BlameResult {
	    path: string;
	    isBinary: boolean;
	    truncated: boolean;
	    totalLines: number;
	    lines: BlameLine[];
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new BlameResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.isBinary = source["isBinary"];
	        this.truncated = source["truncated"];
	        this.totalLines = source["totalLines"];
	        this.lines = this.convertValues(source["lines"], BlameLine);
	        this.command = source["command"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BranchDeleteResult {
	    success: boolean;
	    needsForce: boolean;
	    gitReason?: string;
	    forceCmd?: string;
	    savepointId?: string;
	    savepointLabel?: string;
	    action: ActionResult;
	
	    static createFrom(source: any = {}) {
	        return new BranchDeleteResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.needsForce = source["needsForce"];
	        this.gitReason = source["gitReason"];
	        this.forceCmd = source["forceCmd"];
	        this.savepointId = source["savepointId"];
	        this.savepointLabel = source["savepointLabel"];
	        this.action = this.convertValues(source["action"], ActionResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BranchInfo {
	    name: string;
	    isCurrent: boolean;
	    upstream: string;
	    track: string;
	    hash: string;
	
	    static createFrom(source: any = {}) {
	        return new BranchInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.isCurrent = source["isCurrent"];
	        this.upstream = source["upstream"];
	        this.track = source["track"];
	        this.hash = source["hash"];
	    }
	}
	export class DiffLine {
	    type: string;
	    oldLine: number;
	    newLine: number;
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new DiffLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.oldLine = source["oldLine"];
	        this.newLine = source["newLine"];
	        this.content = source["content"];
	    }
	}
	export class DiffHunk {
	    index: number;
	    header: string;
	    oldStart: number;
	    oldCount: number;
	    newStart: number;
	    newCount: number;
	    kept?: boolean;
	    lines: DiffLine[];
	
	    static createFrom(source: any = {}) {
	        return new DiffHunk(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.header = source["header"];
	        this.oldStart = source["oldStart"];
	        this.oldCount = source["oldCount"];
	        this.newStart = source["newStart"];
	        this.newCount = source["newCount"];
	        this.kept = source["kept"];
	        this.lines = this.convertValues(source["lines"], DiffLine);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DiffFile {
	    oldPath: string;
	    newPath: string;
	    isBinary: boolean;
	    isUntracked: boolean;
	    hunks: DiffHunk[];
	    command?: string;
	
	    static createFrom(source: any = {}) {
	        return new DiffFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.oldPath = source["oldPath"];
	        this.newPath = source["newPath"];
	        this.isBinary = source["isBinary"];
	        this.isUntracked = source["isUntracked"];
	        this.hunks = this.convertValues(source["hunks"], DiffHunk);
	        this.command = source["command"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CommitFileStat {
	    path: string;
	    added: number;
	    deleted: number;
	    isBinary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CommitFileStat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.added = source["added"];
	        this.deleted = source["deleted"];
	        this.isBinary = source["isBinary"];
	    }
	}
	export class CommitInfo {
	    hash: string;
	    shortHash: string;
	    summary: string;
	    author: string;
	    email: string;
	    relativeTime: string;
	    timestamp: number;
	
	    static createFrom(source: any = {}) {
	        return new CommitInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.shortHash = source["shortHash"];
	        this.summary = source["summary"];
	        this.author = source["author"];
	        this.email = source["email"];
	        this.relativeTime = source["relativeTime"];
	        this.timestamp = source["timestamp"];
	    }
	}
	export class CommitDetail {
	    commit: CommitInfo;
	    parents?: string[];
	    renameInfo?: string;
	    files: CommitFileStat[];
	    diffs: DiffFile[];
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new CommitDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.commit = this.convertValues(source["commit"], CommitInfo);
	        this.parents = source["parents"];
	        this.renameInfo = source["renameInfo"];
	        this.files = this.convertValues(source["files"], CommitFileStat);
	        this.diffs = this.convertValues(source["diffs"], DiffFile);
	        this.command = source["command"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class ConflictFile {
	    path: string;
	    indexCode: string;
	    workCode: string;
	    hasMarkers: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ConflictFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.indexCode = source["indexCode"];
	        this.workCode = source["workCode"];
	        this.hasMarkers = source["hasMarkers"];
	    }
	}
	export class ConflictMarkerLine {
	    lineNum: number;
	    section: string;
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new ConflictMarkerLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lineNum = source["lineNum"];
	        this.section = source["section"];
	        this.content = source["content"];
	    }
	}
	export class ConflictFileView {
	    path: string;
	    lines: ConflictMarkerLine[];
	
	    static createFrom(source: any = {}) {
	        return new ConflictFileView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.lines = this.convertValues(source["lines"], ConflictMarkerLine);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class ConflictStatusResult {
	    branch: string;
	    files: ConflictFile[];
	    hasConflicts: boolean;
	    retainedStash?: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new ConflictStatusResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.branch = source["branch"];
	        this.files = this.convertValues(source["files"], ConflictFile);
	        this.hasConflicts = source["hasConflicts"];
	        this.retainedStash = source["retainedStash"];
	        this.command = source["command"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DeletePreview {
	    savepoint: Savepoint;
	    commands: string[];
	    summary: string;
	
	    static createFrom(source: any = {}) {
	        return new DeletePreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.savepoint = this.convertValues(source["savepoint"], Savepoint);
	        this.commands = source["commands"];
	        this.summary = source["summary"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DeviceCodeResponse {
	    deviceCode: string;
	    userCode: string;
	    verificationUri: string;
	    expiresIn: number;
	    interval: number;
	
	    static createFrom(source: any = {}) {
	        return new DeviceCodeResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deviceCode = source["deviceCode"];
	        this.userCode = source["userCode"];
	        this.verificationUri = source["verificationUri"];
	        this.expiresIn = source["expiresIn"];
	        this.interval = source["interval"];
	    }
	}
	export class GitHubAccount {
	    login: string;
	    avatarUrl: string;
	    htmlUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new GitHubAccount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.login = source["login"];
	        this.avatarUrl = source["avatarUrl"];
	        this.htmlUrl = source["htmlUrl"];
	    }
	}
	export class DevicePollResult {
	    status: string;
	    interval?: number;
	    message?: string;
	    account?: GitHubAccount;
	
	    static createFrom(source: any = {}) {
	        return new DevicePollResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.interval = source["interval"];
	        this.message = source["message"];
	        this.account = this.convertValues(source["account"], GitHubAccount);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	export class FileContentResult {
	    hash: string;
	    path: string;
	    isBinary: boolean;
	    lines: string[];
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new FileContentResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.path = source["path"];
	        this.isBinary = source["isBinary"];
	        this.lines = source["lines"];
	        this.command = source["command"];
	    }
	}
	export class FileHistoryEntry {
	    hash: string;
	    shortHash: string;
	    summary: string;
	    author: string;
	    relativeTime: string;
	    timestamp: number;
	    pathAtCommit: string;
	    renamedFrom?: string;
	    added: number;
	    deleted: number;
	    isBinary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FileHistoryEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.shortHash = source["shortHash"];
	        this.summary = source["summary"];
	        this.author = source["author"];
	        this.relativeTime = source["relativeTime"];
	        this.timestamp = source["timestamp"];
	        this.pathAtCommit = source["pathAtCommit"];
	        this.renamedFrom = source["renamedFrom"];
	        this.added = source["added"];
	        this.deleted = source["deleted"];
	        this.isBinary = source["isBinary"];
	    }
	}
	export class FileHistoryResult {
	    path: string;
	    entries: FileHistoryEntry[];
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new FileHistoryResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.entries = this.convertValues(source["entries"], FileHistoryEntry);
	        this.command = source["command"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GitCheckResult {
	    available: boolean;
	    version: string;
	    path: string;
	    error: string;
	    downloadUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new GitCheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.version = source["version"];
	        this.path = source["path"];
	        this.error = source["error"];
	        this.downloadUrl = source["downloadUrl"];
	    }
	}
	
	export class GitHubRepoResponse {
	    name: string;
	    fullName: string;
	    cloneUrl: string;
	    htmlUrl: string;
	    private: boolean;
	
	    static createFrom(source: any = {}) {
	        return new GitHubRepoResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.fullName = source["fullName"];
	        this.cloneUrl = source["cloneUrl"];
	        this.htmlUrl = source["htmlUrl"];
	        this.private = source["private"];
	    }
	}
	export class GitHubStatus {
	    connected: boolean;
	    expired: boolean;
	    deviceFlowConfigured: boolean;
	    account?: GitHubAccount;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new GitHubStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connected = source["connected"];
	        this.expired = source["expired"];
	        this.deviceFlowConfigured = source["deviceFlowConfigured"];
	        this.account = this.convertValues(source["account"], GitHubAccount);
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GraphCommitInfo {
	    hash: string;
	    shortHash: string;
	    parents: string[];
	    refs: string[];
	    isHead: boolean;
	    summary: string;
	    author: string;
	    email: string;
	    relativeTime: string;
	    timestamp: number;
	
	    static createFrom(source: any = {}) {
	        return new GraphCommitInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.shortHash = source["shortHash"];
	        this.parents = source["parents"];
	        this.refs = source["refs"];
	        this.isHead = source["isHead"];
	        this.summary = source["summary"];
	        this.author = source["author"];
	        this.email = source["email"];
	        this.relativeTime = source["relativeTime"];
	        this.timestamp = source["timestamp"];
	    }
	}
	export class GraphLogResult {
	    commits: GraphCommitInfo[];
	    hasMore: boolean;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new GraphLogResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.commits = this.convertValues(source["commits"], GraphCommitInfo);
	        this.hasMore = source["hasMore"];
	        this.command = source["command"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GuardFinding {
	    severity: string;
	    rule: string;
	    file: string;
	    line?: number;
	    excerpt?: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new GuardFinding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.severity = source["severity"];
	        this.rule = source["rule"];
	        this.file = source["file"];
	        this.line = source["line"];
	        this.excerpt = source["excerpt"];
	        this.detail = source["detail"];
	    }
	}
	export class GuardScanResult {
	    clean: boolean;
	    hasBlockers: boolean;
	    hasWarnings: boolean;
	    blockerCount: number;
	    warningCount: number;
	    findings: GuardFinding[];
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new GuardScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clean = source["clean"];
	        this.hasBlockers = source["hasBlockers"];
	        this.hasWarnings = source["hasWarnings"];
	        this.blockerCount = source["blockerCount"];
	        this.warningCount = source["warningCount"];
	        this.findings = this.convertValues(source["findings"], GuardFinding);
	        this.command = source["command"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class IdentityInfo {
	    name: string;
	    email: string;
	    isNoreply: boolean;
	    warning: string;
	    suggestedUsername: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new IdentityInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.email = source["email"];
	        this.isNoreply = source["isNoreply"];
	        this.warning = source["warning"];
	        this.suggestedUsername = source["suggestedUsername"];
	        this.command = source["command"];
	    }
	}
	export class KeepHunkPreview {
	    overlapped: boolean;
	    warning?: string;
	    commands: string[];
	
	    static createFrom(source: any = {}) {
	        return new KeepHunkPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.overlapped = source["overlapped"];
	        this.warning = source["warning"];
	        this.commands = source["commands"];
	    }
	}
	export class PublishResult {
	    success: boolean;
	    remoteAdded: boolean;
	    repo?: GitHubRepoResponse;
	    action: ActionResult;
	    sessionExpired?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PublishResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.remoteAdded = source["remoteAdded"];
	        this.repo = this.convertValues(source["repo"], GitHubRepoResponse);
	        this.action = this.convertValues(source["action"], ActionResult);
	        this.sessionExpired = source["sessionExpired"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RecentRepo {
	    path: string;
	    name: string;
	    lastOpened: string;
	
	    static createFrom(source: any = {}) {
	        return new RecentRepo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.lastOpened = source["lastOpened"];
	    }
	}
	export class RepoInfo {
	    path: string;
	    name: string;
	    branch: string;
	    ahead: number;
	    behind: number;
	
	    static createFrom(source: any = {}) {
	        return new RepoInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.branch = source["branch"];
	        this.ahead = source["ahead"];
	        this.behind = source["behind"];
	    }
	}
	export class RepoRemoteInfo {
	    hasOrigin: boolean;
	    originUrl: string;
	    isGitHub: boolean;
	    githubWebUrl: string;
	    isHttps: boolean;
	    branch: string;
	    hasCommits: boolean;
	    isDetached: boolean;
	    hasUpstream: boolean;
	    upstreamName: string;
	    ahead: number;
	    behind: number;
	
	    static createFrom(source: any = {}) {
	        return new RepoRemoteInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasOrigin = source["hasOrigin"];
	        this.originUrl = source["originUrl"];
	        this.isGitHub = source["isGitHub"];
	        this.githubWebUrl = source["githubWebUrl"];
	        this.isHttps = source["isHttps"];
	        this.branch = source["branch"];
	        this.hasCommits = source["hasCommits"];
	        this.isDetached = source["isDetached"];
	        this.hasUpstream = source["hasUpstream"];
	        this.upstreamName = source["upstreamName"];
	        this.ahead = source["ahead"];
	        this.behind = source["behind"];
	    }
	}
	export class ResetPreview {
	    targetHash: string;
	    shortHash: string;
	    commitCount: number;
	    dirtyCount: number;
	    softCommand: string;
	    mixedCommand: string;
	    hardCommand: string;
	
	    static createFrom(source: any = {}) {
	        return new ResetPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetHash = source["targetHash"];
	        this.shortHash = source["shortHash"];
	        this.commitCount = source["commitCount"];
	        this.dirtyCount = source["dirtyCount"];
	        this.softCommand = source["softCommand"];
	        this.mixedCommand = source["mixedCommand"];
	        this.hardCommand = source["hardCommand"];
	    }
	}
	export class RestorePreview {
	    savepoint: Savepoint;
	    files: CommitFileStat[];
	    untrackedFiles: string[];
	    commands: string[];
	    summary: string;
	    branchMoveWarning?: string;
	
	    static createFrom(source: any = {}) {
	        return new RestorePreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.savepoint = this.convertValues(source["savepoint"], Savepoint);
	        this.files = this.convertValues(source["files"], CommitFileStat);
	        this.untrackedFiles = source["untrackedFiles"];
	        this.commands = source["commands"];
	        this.summary = source["summary"];
	        this.branchMoveWarning = source["branchMoveWarning"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ReviewDiffResult {
	    diff: DiffFile;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new ReviewDiffResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.diff = this.convertValues(source["diff"], DiffFile);
	        this.command = source["command"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ReviewFile {
	    path: string;
	    status: string;
	    added: number;
	    deleted: number;
	    isBinary: boolean;
	    reviewed: boolean;
	    diffHash: string;
	    keptHunks: number;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new ReviewFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.status = source["status"];
	        this.added = source["added"];
	        this.deleted = source["deleted"];
	        this.isBinary = source["isBinary"];
	        this.reviewed = source["reviewed"];
	        this.diffHash = source["diffHash"];
	        this.keptHunks = source["keptHunks"];
	        this.source = source["source"];
	    }
	}
	export class ReviewSummary {
	    baselineKey: string;
	    baselineLabel: string;
	    baselineTime: string;
	    isSavepoint: boolean;
	    savepointId?: string;
	    filesChanged: number;
	    filesAdded: number;
	    filesDeleted: number;
	    totalAdded: number;
	    totalDeleted: number;
	    keptHunks: number;
	    reviewedCount: number;
	    totalFiles: number;
	    files: ReviewFile[];
	    commands: string[];
	
	    static createFrom(source: any = {}) {
	        return new ReviewSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.baselineKey = source["baselineKey"];
	        this.baselineLabel = source["baselineLabel"];
	        this.baselineTime = source["baselineTime"];
	        this.isSavepoint = source["isSavepoint"];
	        this.savepointId = source["savepointId"];
	        this.filesChanged = source["filesChanged"];
	        this.filesAdded = source["filesAdded"];
	        this.filesDeleted = source["filesDeleted"];
	        this.totalAdded = source["totalAdded"];
	        this.totalDeleted = source["totalDeleted"];
	        this.keptHunks = source["keptHunks"];
	        this.reviewedCount = source["reviewedCount"];
	        this.totalFiles = source["totalFiles"];
	        this.files = this.convertValues(source["files"], ReviewFile);
	        this.commands = source["commands"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SavepointListResult {
	    savepoints: Savepoint[];
	    totalCount: number;
	    expiredCount: number;
	    totalBytes: number;
	    totalSizeText: string;
	
	    static createFrom(source: any = {}) {
	        return new SavepointListResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.savepoints = this.convertValues(source["savepoints"], Savepoint);
	        this.totalCount = source["totalCount"];
	        this.expiredCount = source["expiredCount"];
	        this.totalBytes = source["totalBytes"];
	        this.totalSizeText = source["totalSizeText"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StatusFile {
	    path: string;
	    origPath?: string;
	    status: string;
	    group: string;
	    added: number;
	    deleted: number;
	    isBinary: boolean;
	    indexCode: string;
	    workCode: string;
	
	    static createFrom(source: any = {}) {
	        return new StatusFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.origPath = source["origPath"];
	        this.status = source["status"];
	        this.group = source["group"];
	        this.added = source["added"];
	        this.deleted = source["deleted"];
	        this.isBinary = source["isBinary"];
	        this.indexCode = source["indexCode"];
	        this.workCode = source["workCode"];
	    }
	}
	export class StatusResult {
	    branch: string;
	    headOid: string;
	    upstream: string;
	    ahead: number;
	    behind: number;
	    detached: boolean;
	    staged: StatusFile[];
	    changed: StatusFile[];
	    untracked: StatusFile[];
	    dirtyCount: number;
	
	    static createFrom(source: any = {}) {
	        return new StatusResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.branch = source["branch"];
	        this.headOid = source["headOid"];
	        this.upstream = source["upstream"];
	        this.ahead = source["ahead"];
	        this.behind = source["behind"];
	        this.detached = source["detached"];
	        this.staged = this.convertValues(source["staged"], StatusFile);
	        this.changed = this.convertValues(source["changed"], StatusFile);
	        this.untracked = this.convertValues(source["untracked"], StatusFile);
	        this.dirtyCount = source["dirtyCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TrackedFilesResult {
	    files: string[];
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new TrackedFilesResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.files = source["files"];
	        this.command = source["command"];
	    }
	}

}

