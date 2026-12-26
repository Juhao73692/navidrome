package lyrics

import (
	"os"
	"path/filepath"

	"github.com/navidrome/navidrome/conf"
	"github.com/navidrome/navidrome/model"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("RawFiles", func() {
	DescribeTable("uses a Unicode signature as a hint without validating or rewriting the body", func(prefix []byte, charset string) {
		ctx := GinkgoT().Context()
		DeferCleanup(conf.SnapshotConfig())
		conf.Update(func(c *conf.Options) { c.LyricsPriority = ".lrc" })
		dir := GinkgoT().TempDir()
		song := &model.MediaFile{Path: "Track.flac", LibraryPath: dir}
		Expect(os.WriteFile(filepath.Join(dir, "Track.lrc"), prefix, 0600)).To(Succeed())
		files, _, err := RawFiles(ctx, song, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(files).To(HaveLen(1))
		Expect(files[0].CharsetHint).To(Equal(charset))
		_, data, err := RawFiles(ctx, song, files[0].ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(data).To(Equal(prefix))
	},
		Entry("UTF-8 BOM with invalid body", []byte("\xef\xbb\xbf\xff"), "UTF-8"),
		Entry("UTF-16 LE BOM", []byte{0xff, 0xfe, 65, 0}, "UTF-16"),
		Entry("UTF-16 BE BOM", []byte{0xfe, 0xff, 0, 65}, "UTF-16"),
		Entry("UTF-32 LE BOM", []byte{0xff, 0xfe, 0, 0, 65, 0, 0, 0}, "UTF-32"),
		Entry("UTF-32 BE BOM", []byte{0, 0, 0xfe, 0xff, 0, 0, 0, 65}, "UTF-32"),
		Entry("ambiguous bytes without BOM", []byte{0xc2, 0xa9}, ""),
		Entry("incomplete signature", []byte{0xef, 0xbb}, ""),
	)

	It("keeps identical editions distinct, excludes unrelated files and retires changed IDs", func() {
		ctx := GinkgoT().Context()
		DeferCleanup(conf.SnapshotConfig())
		conf.Update(func(c *conf.Options) { c.LyricsPriority = ".lrc" })
		dir := GinkgoT().TempDir()
		song := &model.MediaFile{Path: "Song.mp3", LibraryPath: dir}
		data := []byte("\xef\xbb\xbf[00:01.00]A\r\n")
		write := func(name string, b []byte) { Expect(os.WriteFile(filepath.Join(dir, name), b, 0600)).To(Succeed()) }
		for _, name := range []string{"Song.lrc", "Song.alt.lrc", "Song.live.mp3", "Song.live.lrc", "Song.live.ja.lrc", "Song2.lrc", "Song.txt"} {
			write(name, data)
		}
		write("Song.large.lrc", make([]byte, maxLyricsFileSize+1))
		Expect(os.Symlink(filepath.Join(dir, "Song.lrc"), filepath.Join(dir, "Song.link.lrc"))).To(Succeed())
		files, _, err := RawFiles(ctx, song, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(files).To(HaveLen(2))
		Expect(files[0].ID).NotTo(Equal(files[1].ID))
		Expect(files[0].Hash).To(Equal(files[1].Hash))
		Expect(files[1].Priority).To(BeNumerically(">", files[0].Priority))
		_, got, err := RawFiles(ctx, song, files[1].ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(data))
		write("Song.lrc", []byte("\xef\xbb\xbf[00:01.00]B\r\n"))
		_, _, err = RawFiles(ctx, song, files[1].ID)
		Expect(err).To(MatchError(model.ErrNotFound))
	})
})
