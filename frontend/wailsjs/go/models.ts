export namespace main {
	
	export class AppInfo {
	    baseDir: string;
	    exePath: string;
	    exeFound: boolean;
	    version: string;
	    defaultInputDir: string;
	    defaultOutputPath: string;
	    default3DViewPath: string;
	    defaultDepthPath: string;
	    configPath: string;
	    externalViewer: string;
	    externalViewerArgs: string;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.baseDir = source["baseDir"];
	        this.exePath = source["exePath"];
	        this.exeFound = source["exeFound"];
	        this.version = source["version"];
	        this.defaultInputDir = source["defaultInputDir"];
	        this.defaultOutputPath = source["defaultOutputPath"];
	        this.default3DViewPath = source["default3DViewPath"];
	        this.defaultDepthPath = source["defaultDepthPath"];
	        this.configPath = source["configPath"];
	        this.externalViewer = source["externalViewer"];
	        this.externalViewerArgs = source["externalViewerArgs"];
	    }
	}
	export class ClearResult {
	    deletedCount: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ClearResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deletedCount = source["deletedCount"];
	        this.message = source["message"];
	    }
	}
	export class CorrectionOptions {
	    enabled: boolean;
	    autoLevels: boolean;
	    autoWB: boolean;
	    usePickedWB: boolean;
	    wbGainR: number;
	    wbGainG: number;
	    wbGainB: number;
	    exposure: number;
	    contrast: number;
	    highlights: number;
	    gamma: number;
	    saturation: number;
	    temperature: number;
	    sharpen: number;
	    autoOnFinish: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CorrectionOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.autoLevels = source["autoLevels"];
	        this.autoWB = source["autoWB"];
	        this.usePickedWB = source["usePickedWB"];
	        this.wbGainR = source["wbGainR"];
	        this.wbGainG = source["wbGainG"];
	        this.wbGainB = source["wbGainB"];
	        this.exposure = source["exposure"];
	        this.contrast = source["contrast"];
	        this.highlights = source["highlights"];
	        this.gamma = source["gamma"];
	        this.saturation = source["saturation"];
	        this.temperature = source["temperature"];
	        this.sharpen = source["sharpen"];
	        this.autoOnFinish = source["autoOnFinish"];
	    }
	}
	export class StackOptions {
	    inputDir: string;
	    fileFilter: string;
	    outputPath: string;
	    enable3DView: boolean;
	    view3DPath: string;
	    view3DPoint: string;
	    enableDepth: boolean;
	    depthPath: string;
	    saveSteps: boolean;
	    jpgQuality: number;
	    noCrop: boolean;
	    reference: string;
	    globalAlign: boolean;
	    fullResolutionAlign: boolean;
	    noWhitebalance: boolean;
	    noContrast: boolean;
	    noTransform: boolean;
	    alignOnly: boolean;
	    alignKeepSize: boolean;
	    noAlign: boolean;
	    consistency: number;
	    denoise: number;
	    depthThreshold: number;
	    depthSmoothXY: number;
	    depthSmoothZ: number;
	    removeBg: number;
	    haloRadius: number;
	    threads: number;
	    batchSize: number;
	    noOpenCL: boolean;
	    verbose: boolean;
	
	    static createFrom(source: any = {}) {
	        return new StackOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.inputDir = source["inputDir"];
	        this.fileFilter = source["fileFilter"];
	        this.outputPath = source["outputPath"];
	        this.enable3DView = source["enable3DView"];
	        this.view3DPath = source["view3DPath"];
	        this.view3DPoint = source["view3DPoint"];
	        this.enableDepth = source["enableDepth"];
	        this.depthPath = source["depthPath"];
	        this.saveSteps = source["saveSteps"];
	        this.jpgQuality = source["jpgQuality"];
	        this.noCrop = source["noCrop"];
	        this.reference = source["reference"];
	        this.globalAlign = source["globalAlign"];
	        this.fullResolutionAlign = source["fullResolutionAlign"];
	        this.noWhitebalance = source["noWhitebalance"];
	        this.noContrast = source["noContrast"];
	        this.noTransform = source["noTransform"];
	        this.alignOnly = source["alignOnly"];
	        this.alignKeepSize = source["alignKeepSize"];
	        this.noAlign = source["noAlign"];
	        this.consistency = source["consistency"];
	        this.denoise = source["denoise"];
	        this.depthThreshold = source["depthThreshold"];
	        this.depthSmoothXY = source["depthSmoothXY"];
	        this.depthSmoothZ = source["depthSmoothZ"];
	        this.removeBg = source["removeBg"];
	        this.haloRadius = source["haloRadius"];
	        this.threads = source["threads"];
	        this.batchSize = source["batchSize"];
	        this.noOpenCL = source["noOpenCL"];
	        this.verbose = source["verbose"];
	    }
	}
	export class HistoryEntry {
	    id: string;
	    timestamp: string;
	    dir: string;
	    inputDir?: string;
	    outputFile: string;
	    outputFiles?: string[];
	    view3DFile: string;
	    depthFile: string;
	    fileCount: number;
	    firstFile: string;
	    lastFile: string;
	    durationMs: number;
	    command: string;
	    sizeBytes: number;
	    stackOptions?: StackOptions;
	    corrections?: CorrectionOptions;
	
	    static createFrom(source: any = {}) {
	        return new HistoryEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.timestamp = source["timestamp"];
	        this.dir = source["dir"];
	        this.inputDir = source["inputDir"];
	        this.outputFile = source["outputFile"];
	        this.outputFiles = source["outputFiles"];
	        this.view3DFile = source["view3DFile"];
	        this.depthFile = source["depthFile"];
	        this.fileCount = source["fileCount"];
	        this.firstFile = source["firstFile"];
	        this.lastFile = source["lastFile"];
	        this.durationMs = source["durationMs"];
	        this.command = source["command"];
	        this.sizeBytes = source["sizeBytes"];
	        this.stackOptions = this.convertValues(source["stackOptions"], StackOptions);
	        this.corrections = this.convertValues(source["corrections"], CorrectionOptions);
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
	export class ImportResult {
	    copiedCount: number;
	    deletedCount: number;
	    detectedFilter: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.copiedCount = source["copiedCount"];
	        this.deletedCount = source["deletedCount"];
	        this.detectedFilter = source["detectedFilter"];
	        this.message = source["message"];
	    }
	}
	export class InputFile {
	    name: string;
	    path: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new InputFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.size = source["size"];
	    }
	}
	
	export class ViewerConfig {
	    path: string;
	    args: string;
	
	    static createFrom(source: any = {}) {
	        return new ViewerConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.args = source["args"];
	    }
	}
	export class WBPickResult {
	    r: number;
	    g: number;
	    b: number;
	    gainR: number;
	    gainG: number;
	    gainB: number;
	    hex: string;
	
	    static createFrom(source: any = {}) {
	        return new WBPickResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.r = source["r"];
	        this.g = source["g"];
	        this.b = source["b"];
	        this.gainR = source["gainR"];
	        this.gainG = source["gainG"];
	        this.gainB = source["gainB"];
	        this.hex = source["hex"];
	    }
	}

}

