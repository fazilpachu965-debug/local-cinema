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
	    genres: string[];
	    cast: string[];
	    crew: string[];
	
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
	        this.genres = source["genres"];
	        this.cast = source["cast"];
	        this.crew = source["crew"];
	    }
	}
	export class TrashEntry {
	    id: string;
	    originalPath: string;
	    trashPath: string;
	    deletedAt: number;
	    movie: Movie;

	    static createFrom(source: any = {}) {
	        return new TrashEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.originalPath = source["originalPath"];
	        this.trashPath = source["trashPath"];
	        this.deletedAt = source["deletedAt"];
	        this.movie = this.convertValue(source["movie"], Movie);
	    }

	    convertValue(a: any, classs: any): any {
	        return a ? new classs(a) : a;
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

