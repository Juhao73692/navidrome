package e2e

import (
	"net/http"
	"net/http/httptest"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("rawLyrics v1", func() {
	var id string
	BeforeEach(func() {
		setupTestDB()
		id = doReq("search3", "query", "Sidecar LRC").SearchResult3.Song[0].Id
	})
	It("delivers the exact listed sidecar and serializes XML attributes", func() {
		list := doReq("getRawLyricsList", "id", id).RawLyricsList
		Expect(list).NotTo(BeNil())
		Expect(list.LyricsFiles).To(HaveLen(1))
		f := list.LyricsFiles[0]
		want := lyricFixture("auld-lang-syne.lrc")
		Expect(f.Size).To(Equal(int64(len(want))))
		Expect(f.Format).To(Equal("lrc"))
		w := doRawReq("getRawLyricsFile.view", "id", id, "lyricsId", f.LyricsID)
		Expect(w.Code).To(Equal(200))
		Expect(w.Header().Get("Content-Type")).To(Equal("application/octet-stream"))
		Expect(w.Body.String()).To(Equal(want))
		r := buildReq(adminUser, "getRawLyricsList", "id", id)
		r.URL.RawQuery = strings.Replace(r.URL.RawQuery, "f=json", "f=xml", 1)
		w = httptest.NewRecorder()
		router.ServeHTTP(w, r)
		Expect(w.Body.String()).To(ContainSubstring(`<rawLyricsList><lyricsFiles lyricsId="` + f.LyricsID + `" format="lrc"`))
	})
	It("distinguishes an empty list from a missing song and rejects cross-song IDs", func() {
		empty := doReq("search3", "query", "Embedded Plain").SearchResult3.Song[0].Id
		Expect(doRawReq("getRawLyricsList", "id", empty).Body.String()).To(ContainSubstring(`"lyricsFiles":[]`))
		Expect(doReq("getRawLyricsList", "id", "invalid").Error.Code).To(Equal(int32(70)))
		f := doReq("getRawLyricsList", "id", id).RawLyricsList.LyricsFiles[0]
		w := doRawReq("getRawLyricsFile", "id", empty, "lyricsId", f.LyricsID)
		Expect(w.Header().Get("Content-Type")).To(Equal("text/xml"))
		Expect(w.Body.String()).To(ContainSubstring(`code="70"`))
	})
	It("returns XML even when authentication middleware rejects a JSON request", func() {
		r := httptest.NewRequest(http.MethodGet, "/getRawLyricsFile.view?f=json", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		Expect(w.Header().Get("Content-Type")).To(Equal("text/xml"))
		Expect(w.Body.String()).To(ContainSubstring(`code="10"`))
	})
	It("checks missing parameters before access and denied songs before membership", func() {
		user := createUser("noaccess", "noaccess", "No Access", false)
		files := doReqWithUser(user, "getRawLyricsList", "id", id).RawLyricsList.LyricsFiles
		Expect(files).To(HaveLen(1))
		otherID := doReq("search3", "query", "Sidecar SRT").SearchResult3.Song[0].Id
		other := doReq("getRawLyricsList", "id", otherID).RawLyricsList.LyricsFiles[0]
		Expect(ds.User().SetUserLibraries(ctx, user.ID, []int{})).To(Succeed())
		missing := doReqWithUser(user, "getRawLyricsList", "id", "missing").Error
		Expect(missing.Code).To(Equal(int32(70)))
		Expect(doReqWithUser(user, "getRawLyricsList", "id", id).Error).To(Equal(missing))
		w := doRawReqWithUser(user, "getRawLyricsFile", "id", id, "lyricsId", "")
		Expect(w.Body.String()).To(ContainSubstring(`code="10"`))
		unavailable := doRawReqWithUser(user, "getRawLyricsFile", "id", "missing", "lyricsId", "bogus")
		Expect(unavailable.Body.String()).To(ContainSubstring(`code="70"`))
		for _, lyricsID := range []string{files[0].LyricsID, other.LyricsID, "bogus"} {
			w = doRawReqWithUser(user, "getRawLyricsFile", "id", id, "lyricsId", lyricsID)
			Expect(w.Header().Get("Content-Type")).To(Equal("text/xml"))
			Expect(w.Body.String()).To(Equal(unavailable.Body.String()))
		}
	})
})
