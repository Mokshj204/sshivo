export namespace cloud {
	
	export class Instance {
	    provider: string;
	    id: string;
	    name: string;
	    address: string;
	    private: string;
	    region: string;
	    state: string;
	    tags: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new Instance(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.provider = source["provider"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.address = source["address"];
	        this.private = source["private"];
	        this.region = source["region"];
	        this.state = source["state"];
	        this.tags = source["tags"];
	    }
	}

}

export namespace drives {
	
	export class Drive {
	    path: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new Drive(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	    }
	}

}

export namespace fido {
	
	export class Device {
	    path: string;
	    product: string;
	    manufacturer: string;
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.product = source["product"];
	        this.manufacturer = source["manufacturer"];
	    }
	}

}

export namespace main {
	
	export class DropPlan {
	    termId: string;
	    host: string;
	    dest: string;
	    source: string;
	    names: string[];
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new DropPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.termId = source["termId"];
	        this.host = source["host"];
	        this.dest = source["dest"];
	        this.source = source["source"];
	        this.names = source["names"];
	        this.command = source["command"];
	    }
	}
	export class ExportInfo {
	    created: number;
	    hosts: number;
	    groups: number;
	    snippets: number;
	    keys: number;
	    passwords: number;
	    themes: number;
	    hasSettings: boolean;
	    needsVault: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExportInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.created = source["created"];
	        this.hosts = source["hosts"];
	        this.groups = source["groups"];
	        this.snippets = source["snippets"];
	        this.keys = source["keys"];
	        this.passwords = source["passwords"];
	        this.themes = source["themes"];
	        this.hasSettings = source["hasSettings"];
	        this.needsVault = source["needsVault"];
	    }
	}
	export class RecoveryFile {
	    path: string;
	    drive: string;
	    matches: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RecoveryFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.drive = source["drive"];
	        this.matches = source["matches"];
	    }
	}
	export class SecurityKeyStatus {
	    available: boolean;
	    error?: string;
	    devices: fido.Device[];
	
	    static createFrom(source: any = {}) {
	        return new SecurityKeyStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.error = source["error"];
	        this.devices = this.convertValues(source["devices"], fido.Device);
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
	export class VaultStatus {
	    exists: boolean;
	    unlocked: boolean;
	    hasRecovery: boolean;
	
	    static createFrom(source: any = {}) {
	        return new VaultStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.exists = source["exists"];
	        this.unlocked = source["unlocked"];
	        this.hasRecovery = source["hasRecovery"];
	    }
	}
	export class State {
	    data: model.Data;
	    settings: model.Settings;
	    vault: VaultStatus;
	    version: string;
	    dataDir: string;
	    platform: string;
	    notice: string;
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.data = this.convertValues(source["data"], model.Data);
	        this.settings = this.convertValues(source["settings"], model.Settings);
	        this.vault = this.convertValues(source["vault"], VaultStatus);
	        this.version = source["version"];
	        this.dataDir = source["dataDir"];
	        this.platform = source["platform"];
	        this.notice = source["notice"];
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
	export class UpdateStatus {
	    phase: string;
	    version: string;
	    notes: string;
	    url: string;
	    message: string;
	    progress: number;
	    lastCheck: number;
	    canInstall: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UpdateStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.phase = source["phase"];
	        this.version = source["version"];
	        this.notes = source["notes"];
	        this.url = source["url"];
	        this.message = source["message"];
	        this.progress = source["progress"];
	        this.lastCheck = source["lastCheck"];
	        this.canInstall = source["canInstall"];
	    }
	}

}

export namespace model {
	
	export class Snippet {
	    id: string;
	    name: string;
	    command: string;
	    description: string;
	    tags: string[];
	
	    static createFrom(source: any = {}) {
	        return new Snippet(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.description = source["description"];
	        this.tags = source["tags"];
	    }
	}
	export class Group {
	    id: string;
	    name: string;
	    parentId: string;
	    color: string;
	
	    static createFrom(source: any = {}) {
	        return new Group(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.parentId = source["parentId"];
	        this.color = source["color"];
	    }
	}
	export class Forward {
	    id: string;
	    label: string;
	    type: string;
	    bindHost: string;
	    bindPort: number;
	    destHost: string;
	    destPort: number;
	    autoStart: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Forward(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.type = source["type"];
	        this.bindHost = source["bindHost"];
	        this.bindPort = source["bindPort"];
	        this.destHost = source["destHost"];
	        this.destPort = source["destPort"];
	        this.autoStart = source["autoStart"];
	    }
	}
	export class SerialConfig {
	    port: string;
	    baud: number;
	    dataBits: number;
	    stopBits: string;
	    parity: string;
	
	    static createFrom(source: any = {}) {
	        return new SerialConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.baud = source["baud"];
	        this.dataBits = source["dataBits"];
	        this.stopBits = source["stopBits"];
	        this.parity = source["parity"];
	    }
	}
	export class Host {
	    id: string;
	    label: string;
	    kind: string;
	    address: string;
	    port: number;
	    username: string;
	    auth: string;
	    keyId: string;
	    keyPath: string;
	    jumpHostId: string;
	    groupId: string;
	    tags: string[];
	    color: string;
	    notes: string;
	    favorite: boolean;
	    agentForward: boolean;
	    keepAlive: number;
	    startupCommand: string;
	    env: Record<string, string>;
	    localShell: string;
	    serial?: SerialConfig;
	    forwards: Forward[];
	    source: string;
	    created: number;
	    lastUsed: number;
	
	    static createFrom(source: any = {}) {
	        return new Host(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.kind = source["kind"];
	        this.address = source["address"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.auth = source["auth"];
	        this.keyId = source["keyId"];
	        this.keyPath = source["keyPath"];
	        this.jumpHostId = source["jumpHostId"];
	        this.groupId = source["groupId"];
	        this.tags = source["tags"];
	        this.color = source["color"];
	        this.notes = source["notes"];
	        this.favorite = source["favorite"];
	        this.agentForward = source["agentForward"];
	        this.keepAlive = source["keepAlive"];
	        this.startupCommand = source["startupCommand"];
	        this.env = source["env"];
	        this.localShell = source["localShell"];
	        this.serial = this.convertValues(source["serial"], SerialConfig);
	        this.forwards = this.convertValues(source["forwards"], Forward);
	        this.source = source["source"];
	        this.created = source["created"];
	        this.lastUsed = source["lastUsed"];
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
	export class Data {
	    hosts: Host[];
	    groups: Group[];
	    snippets: Snippet[];
	
	    static createFrom(source: any = {}) {
	        return new Data(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hosts = this.convertValues(source["hosts"], Host);
	        this.groups = this.convertValues(source["groups"], Group);
	        this.snippets = this.convertValues(source["snippets"], Snippet);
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
	
	
	
	
	export class Settings {
	    tabLayout: string;
	    verticalTabWidth: number;
	    theme: string;
	    customTheme: string;
	    lightTheme: string;
	    darkTheme: string;
	    uiFont: string;
	    uiFontSize: number;
	    termFont: string;
	    termFontSize: number;
	    lineHeight: number;
	    cursorStyle: string;
	    cursorBlink: boolean;
	    scrollback: number;
	    copyOnSelect: boolean;
	    rightClickPaste: boolean;
	    gpuRendering: boolean;
	    defaultShell: string;
	    keepAlive: number;
	    autoReconnect: boolean;
	    reconnectMax: number;
	    logSessions: boolean;
	    rememberVault: boolean;
	    autoLockMinutes: number;
	    showHiddenFiles: boolean;
	    sidebarCollapsed: boolean;
	    autoUpdate: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tabLayout = source["tabLayout"];
	        this.verticalTabWidth = source["verticalTabWidth"];
	        this.theme = source["theme"];
	        this.customTheme = source["customTheme"];
	        this.lightTheme = source["lightTheme"];
	        this.darkTheme = source["darkTheme"];
	        this.uiFont = source["uiFont"];
	        this.uiFontSize = source["uiFontSize"];
	        this.termFont = source["termFont"];
	        this.termFontSize = source["termFontSize"];
	        this.lineHeight = source["lineHeight"];
	        this.cursorStyle = source["cursorStyle"];
	        this.cursorBlink = source["cursorBlink"];
	        this.scrollback = source["scrollback"];
	        this.copyOnSelect = source["copyOnSelect"];
	        this.rightClickPaste = source["rightClickPaste"];
	        this.gpuRendering = source["gpuRendering"];
	        this.defaultShell = source["defaultShell"];
	        this.keepAlive = source["keepAlive"];
	        this.autoReconnect = source["autoReconnect"];
	        this.reconnectMax = source["reconnectMax"];
	        this.logSessions = source["logSessions"];
	        this.rememberVault = source["rememberVault"];
	        this.autoLockMinutes = source["autoLockMinutes"];
	        this.showHiddenFiles = source["showHiddenFiles"];
	        this.sidebarCollapsed = source["sidebarCollapsed"];
	        this.autoUpdate = source["autoUpdate"];
	    }
	}

}

export namespace sshx {
	
	export class Answer {
	    ok: boolean;
	    values: string[];
	    save: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Answer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.values = source["values"];
	        this.save = source["save"];
	    }
	}
	export class FileEntry {
	    name: string;
	    path: string;
	    size: number;
	    mode: string;
	    perm: number;
	    isDir: boolean;
	    isLink: boolean;
	    modTime: number;
	
	    static createFrom(source: any = {}) {
	        return new FileEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.size = source["size"];
	        this.mode = source["mode"];
	        this.perm = source["perm"];
	        this.isDir = source["isDir"];
	        this.isLink = source["isLink"];
	        this.modTime = source["modTime"];
	    }
	}
	export class ForwardState {
	    hostId: string;
	    forwardId: string;
	    state: string;
	    message: string;
	    connections: number;
	
	    static createFrom(source: any = {}) {
	        return new ForwardState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostId = source["hostId"];
	        this.forwardId = source["forwardId"];
	        this.state = source["state"];
	        this.message = source["message"];
	        this.connections = source["connections"];
	    }
	}
	export class KnownHost {
	    hosts: string;
	    keyType: string;
	    fingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new KnownHost(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hosts = source["hosts"];
	        this.keyType = source["keyType"];
	        this.fingerprint = source["fingerprint"];
	    }
	}
	export class Transfer {
	    id: string;
	    sftpId: string;
	    direction: string;
	    name: string;
	    source: string;
	    target: string;
	    done: number;
	    total: number;
	    state: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new Transfer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.sftpId = source["sftpId"];
	        this.direction = source["direction"];
	        this.name = source["name"];
	        this.source = source["source"];
	        this.target = source["target"];
	        this.done = source["done"];
	        this.total = source["total"];
	        this.state = source["state"];
	        this.error = source["error"];
	    }
	}

}

export namespace termx {
	
	export class Shell {
	    id: string;
	    name: string;
	    path: string;
	    args: string[];
	
	    static createFrom(source: any = {}) {
	        return new Shell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.args = source["args"];
	    }
	}

}

export namespace themes {
	
	export class FontFile {
	    file: string;
	    family: string;
	    weight: number;
	    style: string;
	
	    static createFrom(source: any = {}) {
	        return new FontFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.family = source["family"];
	        this.weight = source["weight"];
	        this.style = source["style"];
	    }
	}
	export class Fonts {
	    ui: string;
	    terminal: string;
	    uiSize: number;
	    terminalSize: number;
	
	    static createFrom(source: any = {}) {
	        return new Fonts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ui = source["ui"];
	        this.terminal = source["terminal"];
	        this.uiSize = source["uiSize"];
	        this.terminalSize = source["terminalSize"];
	    }
	}
	export class Info {
	    name: string;
	    base: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.base = source["base"];
	        this.error = source["error"];
	    }
	}
	export class Terminal {
	    background: string;
	    foreground: string;
	    cursor: string;
	    cursorAccent: string;
	    selection: string;
	    ansi: string[];
	
	    static createFrom(source: any = {}) {
	        return new Terminal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.background = source["background"];
	        this.foreground = source["foreground"];
	        this.cursor = source["cursor"];
	        this.cursorAccent = source["cursorAccent"];
	        this.selection = source["selection"];
	        this.ansi = source["ansi"];
	    }
	}
	export class Theme {
	    name?: string;
	    base: string;
	    colors: Record<string, string>;
	    terminal: Terminal;
	    fonts: Fonts;
	
	    static createFrom(source: any = {}) {
	        return new Theme(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.base = source["base"];
	        this.colors = source["colors"];
	        this.terminal = this.convertValues(source["terminal"], Terminal);
	        this.fonts = this.convertValues(source["fonts"], Fonts);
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

}

export namespace vault {
	
	export class KeyInfo {
	    id: string;
	    name: string;
	    type: string;
	    publicKey: string;
	    fingerprint: string;
	    encrypted: boolean;
	    created: number;
	    hardware: boolean;
	
	    static createFrom(source: any = {}) {
	        return new KeyInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.type = source["type"];
	        this.publicKey = source["publicKey"];
	        this.fingerprint = source["fingerprint"];
	        this.encrypted = source["encrypted"];
	        this.created = source["created"];
	        this.hardware = source["hardware"];
	    }
	}

}

