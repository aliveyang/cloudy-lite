package app

import (
	"cmp"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

// appLanguage is the language the app is written in. Text is in it, and
// Windows picks the fonts for Han characters by it: in English, as MyGo
// takes an app without catalogs to be, they came from Japanese fonts, which
// lack many simplified characters, so that a line changed font and weight
// from one character to the next.
const appLanguage = "zh-Hans"

// A uiFont is a font the listener can read the app in.
type uiFont struct {
	id    string // kept in settings; empty for the default
	label string
	// family is the list of families text takes, the first one there is
	// drawing it.
	family string
	// files are those of the font in the fonts directory of the app's
	// resources, for a font the system doesn't have.
	files []string
	// imported is the file of a font the listener brought, in the fonts
	// directory of the app's data.
	imported string
}

// Fonts beyond those on offer: any family of the system's, by its name,
// or a font file the listener imported, by the file's name.
const (
	systemFontPrefix   = "sys:"
	importedFontPrefix = "file:"
)

// importedFamily is the family an imported font is registered under, its
// own name aside, so that one file can't hide a system font of its name.
func importedFamily(file string) string {
	return "Cloudy Imported " + strings.TrimSuffix(file, filepath.Ext(file))
}

// uiFonts are the fonts on offer, the default first. System fonts are
// filtered at runtime to those installed on this machine (fontChoices).
var uiFonts = []uiFont{
	{id: "", label: "默认"},
	{id: "yahei", label: "微软雅黑", family: "Microsoft YaHei UI"},
	{id: "dengxian", label: "等线", family: "DengXian"},
	{id: "simhei", label: "黑体", family: "SimHei"},
	{id: "noto-sans-cjk", label: "思源黑体", family: "Noto Sans CJK SC"},
	{id: "source-han-sans", label: "思源黑体 (Adobe)", family: "Source Han Sans SC"},
	{id: "noto-serif", label: "思源宋体", family: "Noto Serif SC"},
	{id: "noto-serif-cjk", label: "思源宋体 (CJK)", family: "Noto Serif CJK SC"},
	{id: "wqy-microhei", label: "文泉驿微米黑", family: "WenQuanYi Micro Hei"},
	{id: "simsun", label: "宋体", family: "SimSun"},
	{id: "wenkai", label: "霞鹜文楷", family: "LXGW WenKai", files: []string{"LXGWWenKai-Regular.ttf", "LXGWWenKai-Medium.ttf"}},
	{id: "kaiti", label: "楷体", family: "KaiTi"},
	{id: "fangsong", label: "仿宋", family: "FangSong"},
}

// defaultFontFamily is the family of the default font. Elsewhere the
// system's reads Chinese well; on Windows Segoe UI has no Han characters.
// Noto Sans SC has Medium and Black as well, where Microsoft YaHei
// has Light, Regular and Bold alone.
func defaultFontFamily() string {
	if runtime.GOOS == "windows" {
		return "Noto Sans SC, Microsoft YaHei UI"
	}
	return ""
}

// fontOf returns the font of an id, the default for one no longer on offer.
func fontOf(id string) uiFont {
	for _, f := range uiFonts {
		if f.id == id {
			return f
		}
	}
	if family, ok := strings.CutPrefix(id, systemFontPrefix); ok && family != "" {
		return uiFont{id: id, label: family, family: family}
	}
	if file, ok := strings.CutPrefix(id, importedFontPrefix); ok && file != "" && file == filepath.Base(file) {
		return uiFont{id: id, label: strings.TrimSuffix(file, filepath.Ext(file)), family: importedFamily(file), imported: file}
	}
	return uiFonts[0]
}

// custom reports a font beyond those on offer, which may lack Han
// characters: the default then draws those.
func (f uiFont) custom() bool { return f.imported != "" || strings.HasPrefix(f.id, systemFontPrefix) }

// A fontLang is a language whose text can read in a font of its own: its
// label in the settings and its sample in the font picker.
type fontLang struct {
	label, sample string
}

// fontLangs are the languages the fonts are chosen for: Chinese, whose
// font is the app's or the lyrics' as a whole, then Latin letters and
// digits, then Japanese, kana and the Han characters of a line with kana.
var fontLangs = []fontLang{
	{"中文", "云音乐 Cloudy 0123"},
	{"英文", "Cloudy Music 0123"},
	{"日文", "きみの歌 Cloudy"},
}

const (
	langChinese = iota
	langLatin
	langJapanese
)

// The families DefineFontFamily defines when another language than
// Chinese has a font of its own.
const (
	uiScriptFamily    = "Cloudy UI Font"
	lyricScriptFamily = "Cloudy Lyric Font"
)

// fontSetting returns the setting of the font of a language, the lyrics'
// or the app's.
func (a *app) fontSetting(lyric bool, lang int) *string {
	s := &a.settings
	switch {
	case lyric && lang == langLatin:
		return &s.LyricFontLatin
	case lyric && lang == langJapanese:
		return &s.LyricFontJa
	case lyric:
		return &s.LyricFont
	case lang == langLatin:
		return &s.FontLatin
	case lang == langJapanese:
		return &s.FontJa
	}
	return &s.Font
}

// fontFamily returns the family list of the font chosen, for the theme:
// a family of its own scripts when English or Japanese has a font apart.
func (a *app) fontFamily() string {
	s := &a.settings
	return scriptFamily(uiScriptFamily, ui.ScriptFonts{Base: familyOf(s.Font), Latin: ownFamily(s.FontLatin), Kana: ownFamily(s.FontJa)})
}

// lyricFamily returns the family list of the lyrics' font: the app's,
// unless the listener chose one of their own (settings.LyricFont) for a
// language. A language the lyrics follow Chinese in takes the app's font
// of it while their Chinese is the app's.
func (a *app) lyricFamily() string {
	s := &a.settings
	if !a.lyricsOwnFont() {
		return a.fontFamily()
	}
	f := ui.ScriptFonts{Base: familyOf(s.LyricFont), Latin: ownFamily(s.LyricFontLatin), Kana: ownFamily(s.LyricFontJa)}
	if s.LyricFont == "" {
		f.Base = familyOf(s.Font)
		f.Latin = cmp.Or(f.Latin, ownFamily(s.FontLatin))
		f.Kana = cmp.Or(f.Kana, ownFamily(s.FontJa))
	}
	return scriptFamily(lyricScriptFamily, f)
}

// lyricsOwnFont reports whether the lyrics have a font of their own, for
// any language.
func (a *app) lyricsOwnFont() bool {
	s := &a.settings
	return s.LyricFont != "" || s.LyricFontLatin != "" || s.LyricFontJa != ""
}

// ownFamily returns the family list of a language's font, "" when it
// follows Chinese.
func ownFamily(id string) string {
	if id == "" {
		return ""
	}
	return familyOf(id)
}

// scriptFamily returns Base, when no language has a font apart, or else
// name, defined to draw each script in its font.
func scriptFamily(name string, f ui.ScriptFonts) string {
	if f.Latin == f.Base {
		f.Latin = ""
	}
	if f.Kana == f.Base {
		f.Kana = ""
	}
	if f.Latin == "" && f.Kana == "" {
		return f.Base
	}
	ui.DefineFontFamily(name, f)
	return name
}

// lyricFace gives e, lyrics or what holds them, the lyrics' font, where
// it is not the app's.
func (a *app) lyricFace(e ui.Element) ui.Element {
	if a.lyricsOwnFont() {
		e.Font(a.lyricFamily())
	}
	return e
}

// familyOf returns the family list of the font of id.
func familyOf(id string) string {
	if f := fontOf(id); f.custom() {
		if def := defaultFontFamily(); def != "" {
			return f.family + ", " + def
		}
		return f.family
	} else if f.id != "" {
		return f.family
	}
	return defaultFontFamily()
}

// readFontFile reads a font file: a variable, for tests to count what the
// settings read.
var readFontFile = os.ReadFile

// loadFont registers all chosen interface and lyric fonts.
func (a *app) loadFont() {
	a.loadUIFont()
	a.loadLyricFonts()
}

// loadUIFont registers only the fonts needed for the initial window frame.
func (a *app) loadUIFont() {
	s := &a.settings
	for _, id := range []string{s.Font, s.FontLatin, s.FontJa} {
		a.loadFontOf(id)
	}
}

// loadLyricFonts registers fonts used by Now Playing and desktop lyrics on
// demand when those views first open.
func (a *app) loadLyricFonts() {
	s := &a.settings
	for _, id := range []string{s.LyricFont, s.LyricFontLatin, s.LyricFontJa} {
		a.loadFontOf(id)
	}
	if s.DeskFont != "" {
		a.loadFontOf(s.DeskFont)
	}
}

// preloadSecondaryFonts reads lyric and desktop-lyric font files off the main
// thread once the home screen has settled, then registers them on the main
// thread so opening Now Playing or desktop lyrics does not stall on disk I/O.
func (a *app) preloadSecondaryFonts() {
	if a.fontPreloaded || a.win == nil {
		return
	}
	a.fontPreloaded = true
	s := &a.settings
	ids := []string{s.LyricFont, s.LyricFontLatin, s.LyricFontJa}
	if s.DeskFont != "" {
		ids = append(ids, s.DeskFont)
	}
	type pendingFont struct {
		id       string
		imported string
		files    []string
	}
	var todo []pendingFont
	seen := map[string]bool{}
	for _, id := range ids {
		f := fontOf(id)
		if f.id == "" || a.fontsLoaded[f.id] || seen[f.id] {
			continue
		}
		if f.imported == "" && len(f.files) == 0 {
			continue
		}
		seen[f.id] = true
		todo = append(todo, pendingFont{id: f.id, imported: f.imported, files: f.files})
	}
	if len(todo) == 0 {
		return
	}
	time.AfterFunc(2*time.Second, func() {
		dir, err := mygo.App.Path(mygo.PathResources)
		type loadedFont struct {
			id       string
			imported string
			blobs    [][]byte
		}
		var ready []loadedFont
		for _, item := range todo {
			if item.imported != "" {
				ready = append(ready, loadedFont{id: item.id, imported: item.imported})
				continue
			}
			if err != nil {
				continue
			}
			blobs := make([][]byte, 0, len(item.files))
			ok := true
			for _, name := range item.files {
				b, rerr := readFontFile(filepath.Join(dir, "fonts", name))
				if rerr != nil {
					ok = false
					break
				}
				blobs = append(blobs, b)
			}
			if ok {
				ready = append(ready, loadedFont{id: item.id, blobs: blobs})
			}
		}
		if len(ready) == 0 {
			return
		}
		a.post(func() {
			if a.fontsLoaded == nil {
				a.fontsLoaded = map[string]bool{}
			}
			for _, lf := range ready {
				if a.fontsLoaded[lf.id] {
					continue
				}
				if lf.imported != "" {
					if rerr := registerImportedFont(lf.imported); rerr == nil {
						a.fontsLoaded[lf.id] = true
					}
					continue
				}
				ok := true
				for _, b := range lf.blobs {
					if rerr := ui.RegisterFont(b, ""); rerr != nil {
						ok = false
						break
					}
				}
				if ok {
					a.fontsLoaded[lf.id] = true
				}
			}
		})
	})
}

func (a *app) loadFontOf(id string) {
	f := fontOf(id)
	if f.imported != "" && !a.fontsLoaded[f.id] {
		if err := registerImportedFont(f.imported); err != nil {
			log.Printf("font %s: %v", f.id, err)
			return
		}
		if a.fontsLoaded == nil {
			a.fontsLoaded = map[string]bool{}
		}
		a.fontsLoaded[f.id] = true
		return
	}
	if len(f.files) == 0 || a.fontsLoaded[f.id] {
		return
	}
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		log.Printf("font %s: %v", f.id, err)
		return
	}
	for _, name := range f.files {
		b, err := readFontFile(filepath.Join(dir, "fonts", name))
		if err == nil {
			err = ui.RegisterFont(b, "")
		}
		if err != nil {
			log.Printf("font %s: %v", f.id, err)
			return
		}
	}
	if a.fontsLoaded == nil {
		a.fontsLoaded = map[string]bool{}
	}
	a.fontsLoaded[f.id] = true
}

// fontChoices returns the fonts this computer can show, read once.
func (a *app) fontChoices() []uiFont {
	if a.fontList != nil {
		return a.fontList
	}
	families := map[string]bool{}
	for _, f := range ui.FontFamilies() {
		families[strings.ToLower(f.Name)] = true
	}
	dir, _ := mygo.App.Path(mygo.PathResources)
	a.fontList = slices.DeleteFunc(slices.Clone(uiFonts), func(f uiFont) bool {
		if f.id == "" || families[strings.ToLower(f.family)] {
			return false
		}
		return len(f.files) == 0 || !fileExists(filepath.Join(dir, "fonts", f.files[0]))
	})
	return a.fontList
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// importedFontsDir is where fonts the listener imports are kept.
func importedFontsDir() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "fonts"), nil
}

// registerImportedFont registers a font imported before, by its file.
func registerImportedFont(file string) error {
	dir, err := importedFontsDir()
	if err != nil {
		return err
	}
	b, err := readFontFile(filepath.Join(dir, file))
	if err != nil {
		return err
	}
	return ui.RegisterFont(b, importedFamily(file))
}

// systemFontNames lists the families of the system, sorted, without those
// the app registered and the vertical ones Windows names with an @.
func systemFontNames() []string {
	var names []string
	seen := map[string]bool{}
	for _, f := range ui.FontFamilies() {
		key := strings.ToLower(f.Name)
		if f.Registered || f.Name == "" || strings.HasPrefix(f.Name, "@") || seen[key] {
			continue
		}
		seen[key] = true
		names = append(names, f.Name)
	}
	slices.SortFunc(names, func(x, y string) int { return strings.Compare(strings.ToLower(x), strings.ToLower(y)) })
	return names
}
