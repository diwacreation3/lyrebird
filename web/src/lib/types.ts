export interface Track {
	id: string;
	title: string;
	artist: string;
	album?: string;
	coverUrl?: string;
	streamUrl: string;
}
