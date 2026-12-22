package netease

import (
	"netease-music-mygo/internal/kugou"
)

// Video is an MV or a video an artist has: what their page lists, and what
// an event shares. URL is a stream the source already named, which a video
// from KuGou's own lists leaves empty, as its stream is asked for by Hash.
type Video struct {
	ID       int64
	Name     string
	Artist   string
	Cover    string
	Duration int64 // milliseconds
	Hash     string
	URL      string
}

// ArtistVideos returns a page of a singer's videos, and whether more follow.
func ArtistVideos(id int64, limit, offset int) ([]Video, bool, error) {
	c, err := kuGou()
	if err != nil {
		return nil, false, err
	}
	if limit <= 0 {
		limit = 30
	}
	vs, more, err := kugou.ArtistVideos(c, id, offset/limit+1, limit)
	if err != nil {
		return nil, false, err
	}
	out := make([]Video, 0, len(vs))
	for _, v := range vs {
		out = append(out, Video{
			ID: v.ID, Name: v.Name, Artist: v.Artist, Cover: v.Cover,
			Duration: v.Duration, Hash: v.Hash,
		})
	}
	return out, more, nil
}

// VideoURL returns where a video streams from: the URL it came with, or the
// one KuGou serves its hash at.
func VideoURL(v *Video) (string, error) {
	if v == nil {
		return "", ErrUnavailable
	}
	if v.URL != "" {
		return v.URL, nil
	}
	if v.Hash == "" {
		return "", ErrUnavailable
	}
	c, err := kuGou()
	if err != nil {
		return "", err
	}
	return kugou.VideoURL(c, v.Hash)
}
