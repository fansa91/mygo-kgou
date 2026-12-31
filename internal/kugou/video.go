package kugou

import (
	"encoding/json"
	"strconv"
	"strings"
)

// videoHost is the service that lists a singer's videos, on a host of its
// own rather than behind the gateway. A test may point it at a server of
// its own.
var videoHost = "https://openapicdn.kugou.com"

// Video is an MV or a video an artist's page lists. Its stream is asked for
// by Hash, which is the clearest of the qualities the list carried; Qualities
// are the other streams the same list offered, clearest first.
type Video struct {
	ID        int64
	Name      string
	Artist    string
	Cover     string
	Duration  int64 // milliseconds
	Hash      string
	Qualities []Quality
}

// Quality is one of the streams a video's list carries: a name for the
// listener and the hash its stream is asked for by.
type Quality struct {
	Label string
	Hash  string
}

// ArtistVideos returns a page of a singer's videos, and whether another
// page follows.
func ArtistVideos(c *Client, id int64, page, size int) ([]Video, bool, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 30
	}
	var res struct {
		Data []map[string]any `json:"data"`
	}
	err := c.send("GET", request{
		Base: videoHost,
		Path: "/kmr/v1/author/videos",
		Params: map[string]string{
			"author_id":  strconv.FormatInt(id, 10),
			"is_fanmade": "",
			"tag_idx":    "",
			"pagesize":   strconv.Itoa(size),
			"page":       strconv.Itoa(page),
		},
	}, &res)
	if err != nil {
		return nil, false, err
	}
	out := make([]Video, 0, len(res.Data))
	for _, l := range res.Data {
		v := Video{
			ID:        pickInt(l, "video_id", "id"),
			Name:      clean(pickString(l, "video_name", "name", "title")),
			Artist:    clean(pickString(l, "author_name", "singer_name", "user_name")),
			Duration:  pickInt(l, "timelength", "duration"),
			Hash:      videoHash(l),
			Qualities: videoQualities(l),
		}
		// The wide still is the one that fits a card; the square cover is
		// there for the videos that have no wide one.
		pic := pickString(l, "hdpic", "cover")
		if pic == "" || pic == pickString(l, "cover") {
			pic = pickString(l, "cover", "hdpic")
		}
		v.Cover = sized(pic)
		out = append(out, v)
	}
	return out, len(out) == size, nil
}

// videoQualities lists the streams a video's list carries, clearest first:
// the 2K, 1080p, 720p, 480p and 360p MP4s it names.
func videoQualities(l map[string]any) []Quality {
	h264, ok := l["h264"].(map[string]any)
	if !ok {
		return nil
	}
	var out []Quality
	for _, q := range []struct{ key, label string }{
		{"qhd", "2K"}, {"fhd", "1080P"}, {"hd", "720P"}, {"sd", "480P"}, {"ld", "360P"},
	} {
		if h := strings.TrimSpace(pickString(h264, q.key+"_hash")); h != "" {
			out = append(out, Quality{Label: q.label, Hash: h})
		}
	}
	return out
}

// videoHash picks the stream a video should play: the 720p MP4 where it has
// one, and the other qualities from the clearer to the lowest when it does
// not.
func videoHash(l map[string]any) string {
	if h264, ok := l["h264"].(map[string]any); ok {
		for _, k := range []string{"hd_hash", "fhd_hash", "qhd_hash", "sd_hash", "ld_hash"} {
			if h := strings.TrimSpace(pickString(h264, k)); h != "" {
				return h
			}
		}
	}
	return strings.TrimSpace(pickString(l, "hash"))
}

// VideoURL returns where a video streams from, by the hash its list carried.
func VideoURL(c *Client, hash string) (string, error) {
	if hash == "" {
		return "", ErrUnavailable
	}
	raw, err := c.do("GET", call{
		Router: "trackermv.kugou.com",
		Path:   "/v2/interface/index",
		Params: map[string]string{
			"backupdomain": "1", "cmd": "123", "ext": "mp4",
			"ismp3": "0", "hash": hash, "pid": "1", "type": "1",
		},
		Key: true,
	})
	if err != nil {
		return "", err
	}
	var res struct {
		Data map[string]struct {
			DownURL string   `json:"downurl"`
			Backup  []string `json:"backupdownurl"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", err
	}
	for _, d := range res.Data {
		if d.DownURL != "" {
			return d.DownURL, nil
		}
		if len(d.Backup) > 0 && d.Backup[0] != "" {
			return d.Backup[0], nil
		}
	}
	return "", ErrUnavailable
}
