// Command commons finds and downloads a freely licensed picture from Wikimedia
// Commons for a card, in one step (relify spec, "The visual test"):
//
//	go run ./cmd/commons -search "Ha Long Bay karst"
//	go run ./cmd/commons -file "File:Ha Long Bay.jpg" -out content/images/vietnam/north/ha-long.jpg
//
// -search lists candidates with their licence and size, marking those REL may
// not use. -file checks the licence, downloads the picture at phone width
// (960px by default) and prints the YAML for the card's image item: file and
// credit, with alt and caption left for the writer, who must still look at
// the picture.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const api = "https://commons.wikimedia.org/w/api.php"

// userAgent names the tool, as Wikimedia asks of automated clients.
const userAgent = "REL-relify/0.1 (commons helper)"

func main() {
	search := flag.String("search", "", "list Commons files matching these words")
	file := flag.String("file", "", `Commons file title to download, e.g. "File:Ha Long Bay.jpg"`)
	out := flag.String("out", "", "where to save the picture (e.g. content/images/<deck>/<name>.jpg)")
	width := flag.Int("width", 960, "download width in pixels")
	limit := flag.Int("limit", 8, "how many search results to list")
	flag.Parse()

	switch {
	case *search != "":
		must(listCandidates(*search, *limit, *width))
	case *file != "" && *out != "":
		must(download(*file, *out, *width))
	default:
		flag.Usage()
		os.Exit(2)
	}
}

func listCandidates(words string, limit, width int) error {
	q := url.Values{
		"action": {"query"}, "format": {"json"}, "generator": {"search"},
		"gsrsearch": {words + " filetype:bitmap"}, "gsrnamespace": {"6"}, "gsrlimit": {fmt.Sprint(limit)},
		"prop": {"imageinfo"}, "iiprop": {"url|size|extmetadata"}, "iiurlwidth": {fmt.Sprint(width)},
	}
	var res queryResult
	if err := get(q, &res); err != nil {
		return err
	}
	if len(res.Query.Pages) == 0 {
		fmt.Println("no files found")
		return nil
	}
	for _, p := range res.Query.Pages {
		if len(p.ImageInfo) == 0 {
			continue
		}
		info := p.ImageInfo[0]
		lic := info.licence()
		mark := "ok "
		if !Reusable(lic) {
			mark = "NO "
		}
		fmt.Printf("%s %s\n    %dx%d, %s, by %s\n    %s\n", mark, p.Title, info.Width, info.Height, lic, info.artist(), oneLine(info.description(), 140))
	}
	return nil
}

func download(title, out string, width int) error {
	if !strings.HasPrefix(title, "File:") {
		title = "File:" + title
	}
	q := url.Values{
		"action": {"query"}, "format": {"json"}, "titles": {title},
		"prop": {"imageinfo"}, "iiprop": {"url|size|extmetadata"}, "iiurlwidth": {fmt.Sprint(width)},
	}
	var res queryResult
	if err := get(q, &res); err != nil {
		return err
	}
	var info *imageInfo
	for _, p := range res.Query.Pages {
		if len(p.ImageInfo) > 0 {
			info = &p.ImageInfo[0]
		}
	}
	if info == nil {
		return fmt.Errorf("%s: not found on Commons", title)
	}
	lic := info.licence()
	if !Reusable(lic) {
		return fmt.Errorf("%s: licence %q does not allow reuse in REL", title, lic)
	}
	src := info.ThumbURL
	if src == "" {
		src = info.URL
	}
	if err := fetchTo(src, out); err != nil {
		return err
	}
	fmt.Printf("saved %s (%dx%d)\n\n", out, info.ThumbWidth, info.ThumbHeight)
	fmt.Printf("- image:\n    file: %s\n    alt: \"\"      # what the picture shows, for someone who can't see it\n    caption: \"\"  # what to notice in it (spec, \"The visual test\")\n    credit: %q\n",
		out, Credit(info.artist(), lic))
	fmt.Printf("\nCommons description: %s\nLook at the picture before using it.\n", oneLine(info.description(), 300))
	return nil
}

// Reusable reports whether a Commons licence lets REL reuse a picture:
// public domain, CC0, and CC BY or CC BY-SA in any version. Non-commercial,
// no-derivatives and fair-use files are refused.
func Reusable(licence string) bool {
	l := strings.ToLower(strings.TrimSpace(licence))
	words := strings.FieldsFunc(l, func(r rune) bool { return r == ' ' || r == '-' || r == '_' || r == '/' })
	switch {
	case l == "":
		return false
	case slices.Contains(words, "nc"), slices.Contains(words, "nd"), strings.Contains(l, "fair use"), strings.Contains(l, "non-free"):
		return false
	case strings.Contains(l, "public domain"), l == "pd", strings.HasPrefix(l, "pd-"), strings.HasPrefix(l, "pd "), strings.Contains(l, "cc0"):
		return true
	case strings.HasPrefix(l, "cc by"), strings.HasPrefix(l, "cc-by"):
		return true
	}
	return false
}

// Credit is the card's credit line, in the form the spec asks for.
func Credit(artist, licence string) string {
	if artist == "" {
		artist = "Unknown author"
	}
	return fmt.Sprintf("%s, via Wikimedia Commons, %s", artist, licence)
}

// StripHTML turns Commons' HTML metadata (an artist is often a link) into
// plain text.
func StripHTML(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

type queryResult struct {
	Query struct {
		Pages map[string]struct {
			Title     string      `json:"title"`
			ImageInfo []imageInfo `json:"imageinfo"`
		} `json:"pages"`
	} `json:"query"`
}

type imageInfo struct {
	URL         string `json:"url"`
	ThumbURL    string `json:"thumburl"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	ThumbWidth  int    `json:"thumbwidth"`
	ThumbHeight int    `json:"thumbheight"`
	Meta        map[string]struct {
		Value any `json:"value"`
	} `json:"extmetadata"`
}

func (i *imageInfo) meta(key string) string {
	v, ok := i.Meta[key]
	if !ok {
		return ""
	}
	s, _ := v.Value.(string)
	return StripHTML(s)
}

func (i *imageInfo) licence() string     { return i.meta("LicenseShortName") }
func (i *imageInfo) artist() string      { return i.meta("Artist") }
func (i *imageInfo) description() string { return i.meta("ImageDescription") }

// get calls the Commons API, waiting and retrying when it rate-limits.
func get(q url.Values, into any) error {
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(5*attempt) * time.Second)
		}
		resp, err := request(api + "?" + q.Encode())
		if err != nil {
			lastErr = err
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("commons: %s", resp.Status)
			continue
		}
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("commons: %s", resp.Status)
		}
		return json.Unmarshal(body, into)
	}
	return lastErr
}

func fetchTo(src, out string) error {
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(5*attempt) * time.Second)
		}
		resp, err := request(src)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			lastErr = fmt.Errorf("download %s: %s", src, resp.Status)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			resp.Body.Close()
			return err
		}
		f, err := os.Create(out)
		if err != nil {
			resp.Body.Close()
			return err
		}
		_, err = io.Copy(f, resp.Body)
		resp.Body.Close()
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return err
	}
	return lastErr
}

func request(u string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	return (&http.Client{Timeout: 30 * time.Second}).Do(req)
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > n {
		return string([]rune(s)[:n]) + "…"
	}
	return s
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
