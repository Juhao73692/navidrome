package subsonic

import (
	"net/http"
	"strconv"

	"github.com/navidrome/navidrome/core/lyrics"
	"github.com/navidrome/navidrome/model"
	"github.com/navidrome/navidrome/server/subsonic/responses"
	"github.com/navidrome/navidrome/utils/req"
)

func (api *Router) rawLyricsSong(r *http.Request) (*model.MediaFile, error) {
	id, err := req.Params(r).String("id")
	if err != nil {
		return nil, err
	}
	// Use the caller's scoped lookup so hidden and missing songs both return 70.
	return api.ds.MediaFile().Get(r.Context(), id)
}

func (api *Router) GetRawLyricsList(r *http.Request) (*responses.Subsonic, error) {
	mf, err := api.rawLyricsSong(r)
	if err != nil {
		return nil, err
	}
	files, _, err := lyrics.RawFiles(r.Context(), mf, "")
	if err != nil {
		return nil, err
	}
	list := make([]responses.RawLyricsFile, 0, len(files))
	for _, f := range files {
		list = append(list, responses.RawLyricsFile{
			LyricsID: f.ID, Format: f.Format, Label: f.Label, Charset: f.CharsetHint,
			Size: f.Size, Hash: f.Hash, Priority: f.Priority,
		})
	}
	response := newResponse()
	response.RawLyricsList = &responses.RawLyricsList{LyricsFiles: list}
	return response, nil
}

func (api *Router) GetRawLyricsFile(w http.ResponseWriter, r *http.Request) (*responses.Subsonic, error) {
	wanted, err := req.Params(r).String("lyricsId")
	if err != nil {
		return nil, err
	}
	mf, err := api.rawLyricsSong(r)
	if err != nil {
		return nil, err
	}
	_, data, err := lyrics.RawFiles(r.Context(), mf, wanted)
	if err != nil {
		return nil, err
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "private, no-store")
	if _, err = w.Write(data); err != nil {
		panic(http.ErrAbortHandler)
	}
	return nil, nil
}
