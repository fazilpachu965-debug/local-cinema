export namespace main {
	
	export class Movie {
	    id: string;
	    title: string;
	    year: string;
	    quality: string;
	    fileName: string;
	    size: string;
	    addedAt: number;
	    posterUrl: string;
	    backdropUrl: string;
	    overview: string;
	
	    static createFrom(source: any = {}) {
	        return new Movie(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.year = source["year"];
	        this.quality = source["quality"];
	        this.fileName = source["fileName"];
	        this.size = source["size"];
	        this.addedAt = source["addedAt"];
	        this.posterUrl = source["posterUrl"];
	        this.backdropUrl = source["backdropUrl"];
	        this.overview = source["overview"];
	    }
	}
	export class MetadataRefreshResult {
	    movies: Movie[];
	    updated: number;
	    unmatched: number;
	
	    static createFrom(source: any = {}) {
	        return new MetadataRefreshResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.movies = this.convertValues(source["movies"], Movie);
	        this.updated = source["updated"];
	        this.unmatched = source["unmatched"];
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

