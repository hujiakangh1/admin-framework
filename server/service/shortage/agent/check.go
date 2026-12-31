package agent

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
)

// facts are the figures and names that an answer may use.
type facts struct {
	names     map[string]bool // texts of the results that hold a digit, in lower case
	documents map[string]bool // document numbers as they are written
	numbers   map[string]bool
	dates     []day
	succeeded bool
}

// day is a date, or a part of one: a zero is not known.
type day struct{ year, month, day int }

func (d day) fits(known day) bool {
	return (d.year == 0 || d.year == known.year) && (d.month == 0 || d.month == known.month) && (d.day == 0 || d.day == known.day)
}

// documentKeys are the fields of the results that hold document numbers.
var documentKeys = map[string]bool{"order": true, "number": true, "list": true, "source": true, "purchase": true}

func newFacts() *facts {
	return &facts{names: map[string]bool{}, documents: map[string]bool{}, numbers: map[string]bool{}}
}

func factsOf(results []any) *facts {
	f := newFacts()
	for _, value := range results {
		if _, failed := value.(failure); !failed {
			f.succeeded = true
		}
		decoder := json.NewDecoder(strings.NewReader(encode(value)))
		decoder.UseNumber()
		var tree any
		if decoder.Decode(&tree) == nil {
			f.learn("", tree)
		}
	}
	return f
}

func (f *facts) learn(key string, value any) {
	switch v := value.(type) {
	case map[string]any:
		for k, one := range v {
			f.learn(k, one)
		}
	case []any:
		for _, one := range v {
			f.learn(key, one)
		}
	case json.Number:
		f.numbers[canonical(strings.TrimPrefix(v.String(), "-"))] = true
	case string:
		if v == "" {
			return
		}
		if documentKeys[key] {
			f.documents[v] = true
		}
		text := plain(v)
		found := scan(text)
		f.dates = append(f.dates, found.dates...)
		for _, n := range found.numbers {
			f.numbers[n.value] = true
		}
		for _, id := range found.identifiers {
			f.names[id] = true
		}
		if utf8.RuneCountInString(text) <= 80 && strings.ContainsAny(text, "0123456789") {
			f.names[text] = true
		}
	}
}

func (f *facts) documentList() []string {
	list := []string{}
	for number := range f.documents {
		list = append(list, number)
	}
	slices.Sort(list)
	return list
}

var conclusion = regexp.MustCompile(`不缺|不会缺|没有缺|无缺|会缺|够用|足够|充足|齐套`)

// check compares an answer with the results it is based on and returns what
// is wrong with it. It finds invented numbers, not true ones in a wrong place;
// that is why the page always shows the calculated lines as well.
func check(answer, question string, f *facts) (problems []string) {
	text := plain(answer)
	if !f.succeeded && conclusion.MatchString(text) {
		problems = append(problems, "还没有用工具查到数据，不能下结论")
	}
	if f.succeeded && len(f.documents) > 0 {
		named := false
		for number := range f.documents {
			named = named || mentions(text, plain(number))
		}
		if !named {
			problems = append(problems, "没有写出依据的单据号")
		}
	}
	asked := scan(plain(question))
	allowed := map[string]bool{}
	for _, n := range asked.numbers {
		allowed[n.value] = true
	}
	dates := slices.Concat(f.dates, asked.dates)

	found := scan(listMarker.ReplaceAllString(strip(text, f.names), "${1}|"))
	var unknown []string
	unknown = append(unknown, found.identifiers...)
	for i, d := range found.dates {
		if !slices.ContainsFunc(dates, d.fits) {
			unknown = append(unknown, found.dateTexts[i])
		}
	}
	for _, n := range found.numbers {
		if n.converted || !n.casual && !f.numbers[n.value] && !allowed[n.value] {
			unknown = append(unknown, n.text)
		}
	}
	slices.Sort(unknown)
	for _, one := range slices.Compact(unknown) {
		problems = append(problems, "查询结果里没有 "+strings.ToUpper(strings.TrimSpace(one)))
	}
	return problems
}

// plain writes full-width characters and special hyphens in the usual way.
func plain(text string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		switch {
		case r >= '０' && r <= '９', r >= 'Ａ' && r <= 'Ｚ', r >= 'ａ' && r <= 'ｚ':
			return r - '０' + '0'
		case r >= '\u2010' && r <= '\u2013', r == '\u2212', r == '－':
			return '-'
		case r == '％':
			return '%'
		case r == '．':
			return '.'
		}
		return r
	}, text))
}

// strip takes the known names out of a text, the longest first, so that the
// digits in them are not taken for figures.
func strip(text string, names map[string]bool) string {
	var ordered []string
	for name := range names {
		ordered = append(ordered, name)
	}
	slices.SortFunc(ordered, func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	for _, name := range ordered {
		for from := 0; ; {
			i := find(text, name, from)
			if i < 0 {
				break
			}
			text = text[:i] + "|" + text[i+len(name):]
			from = i + 1
		}
	}
	return text
}

func mentions(text, name string) bool { return find(text, name, 0) >= 0 }

// find looks for a name that is not a part of a longer one.
func find(text, name string, from int) int {
	for name != "" && from <= len(text) {
		i := strings.Index(text[from:], name)
		if i < 0 {
			return -1
		}
		i += from
		end := i + len(name)
		before := !wordy(name[0]) || !joins(reversed(text[max(0, i-2):i]))
		after := !wordy(name[len(name)-1]) || !joins(text[end:min(len(text), end+2)])
		if before && after {
			return i
		}
		from = i + 1
	}
	return -1
}

func wordy(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' }

// joins tells whether the text next to a name continues it.
func joins(next string) bool {
	if next == "" {
		return false
	}
	return wordy(next[0]) || len(next) > 1 && strings.ContainsRune("-_.", rune(next[0])) && wordy(next[1])
}

func reversed(s string) string {
	raw := []byte(s)
	slices.Reverse(raw)
	return string(raw)
}

type number struct {
	value     string
	text      string
	converted bool // a percentage or a multiple, which only a calculation gives
	casual    bool // need not be in the results
}

type scanned struct {
	identifiers []string
	dates       []day
	dateTexts   []string
	numbers     []number
}

var (
	listMarker  = regexp.MustCompile(`(?m)^([\s>*#-]*)[(（]?\d{1,2}[.、)）](?:\s|[^\d\s])`)
	fullDate    = regexp.MustCompile(`(\d{4})\s*[-/.年]\s*(\d{1,2})\s*[-/.月]\s*(\d{1,2})(?:\s*[日号])?`)
	monthAndDay = regexp.MustCompile(`(\d{1,2})\s*月\s*(\d{1,2})\s*[日号]?`)
	partOfDate  = regexp.MustCompile(`(\d{4})\s*年(?:\s*(\d{1,2})\s*月)?|(\d{1,2})\s*月|(\d{1,2})\s*[日号]`)
	shortDate   = regexp.MustCompile(`^(\d{1,2})[-/](\d{1,2})$`)
	word        = regexp.MustCompile(`[a-z0-9]+(?:,\d{3})*(?:[-_./][a-z0-9]+)*`)
	amount      = regexp.MustCompile(`^(\d{1,3}(?:,\d{3})+|\d+)(\.\d+)?([a-z]*)$`)
	chinese     = regexp.MustCompile(`([一二两三四五六七八九十百千]+)\s*(?:个|张|条|种|天|周|件|套|台|只|次|项|家|笔|行|米|千克|公斤)`)
)

// scan finds everything in a plain text that looks like a figure, a date or a
// document number.
func scan(text string) (s scanned) {
	take := func(pattern *regexp.Regexp, use func(groups []string) bool) {
		text = pattern.ReplaceAllStringFunc(text, func(match string) string {
			if use(pattern.FindStringSubmatch(match)) {
				return "|"
			}
			return match
		})
	}
	date := func(match string, year, month, dayOfMonth string) bool {
		d := day{atoi(year), atoi(month), atoi(dayOfMonth)}
		if d.month > 12 || d.day > 31 {
			return false
		}
		s.dates, s.dateTexts = append(s.dates, d), append(s.dateTexts, match)
		return true
	}
	// A document number can hold what looks like a date, so words go first.
	text = word.ReplaceAllStringFunc(text, func(match string) string {
		switch {
		case fullDate.MatchString(match) && fullDate.FindString(match) == match:
			return match
		case shortDate.MatchString(match):
			return match
		case strings.IndexFunc(match, func(r rune) bool { return r >= '0' && r <= '9' }) < 0:
			return "|"
		case amount.MatchString(match):
			return match
		}
		if parts := strings.FieldsFunc(match, func(r rune) bool { return r == '-' || r == '/' }); len(parts) == 2 && isAmount(parts[0]) && isAmount(parts[1]) {
			return parts[0] + "|" + parts[1]
		}
		s.identifiers = append(s.identifiers, match)
		return "|"
	})
	take(fullDate, func(g []string) bool { return date(g[0], g[1], g[2], g[3]) })
	take(monthAndDay, func(g []string) bool { return date(g[0], "", g[1], g[2]) })
	take(partOfDate, func(g []string) bool {
		if g[4] != "" {
			return date(g[0], "", "", g[4])
		}
		return date(g[0], g[1], g[2]+g[3], "")
	})
	take(word, func(g []string) bool {
		if m := shortDate.FindStringSubmatch(g[0]); m != nil {
			return date(g[0], "", m[1], m[2])
		}
		return false
	})
	take(chinese, func(g []string) bool {
		if n := chineseNumber(g[1]); n > 2 {
			s.numbers = append(s.numbers, number{value: strconv.Itoa(n), text: g[0]})
		} else if n == 2 { // "two reasons" is a way of speaking
			s.numbers = append(s.numbers, number{value: "2", text: g[0], casual: true})
		}
		return true
	})
	for _, at := range word.FindAllStringIndex(text, -1) {
		match := text[at[0]:at[1]]
		m := amount.FindStringSubmatch(match)
		whole := strings.ReplaceAll(m[1], ",", "")
		if len(whole) > 1 && whole[0] == '0' {
			s.identifiers = append(s.identifiers, match) // the end of a shortened number
			continue
		}
		n := number{value: canonical(whole + m[2]), text: match}
		rest := strings.TrimLeft(text[at[1]:], " ")
		for _, unit := range []string{"%", "成", "万", "千", "百", "倍"} {
			if strings.HasPrefix(rest, unit) && !strings.HasPrefix(rest, "千克") {
				n.text, n.converted = match+unit, true
			}
		}
		s.numbers = append(s.numbers, n)
	}
	return s
}

func isAmount(text string) bool {
	m := amount.FindStringSubmatch(text)
	return m != nil && !(len(m[1]) > 1 && m[1][0] == '0')
}

func canonical(text string) string {
	if q, err := model.ParseQty(text); err == nil {
		return q.String()
	}
	return text
}

func atoi(text string) int {
	n, _ := strconv.Atoi(text)
	return n
}

// chineseNumber reads numbers below ten thousand, 0 when it cannot.
func chineseNumber(text string) int {
	digits := map[rune]int{'一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	units := map[rune]int{'十': 10, '百': 100, '千': 1000}
	total, last := 0, 0
	for i, r := range text {
		if unit := units[r]; unit > 0 {
			if last == 0 {
				if i > 0 && r != '十' {
					return 0
				}
				last = 1
			}
			total, last = total+last*unit, 0
		} else {
			if last > 0 {
				return 0
			}
			last = digits[r]
		}
	}
	return total + last
}
