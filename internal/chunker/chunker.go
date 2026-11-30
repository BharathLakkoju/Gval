package chunker

import (
	"bufio"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"gval/internal/types"
)

const (
	DefaultMaxBytes = 900
	DefaultMinBytes = 40
)

var (
	headingRe = regexp.MustCompile(`^(#{1,6})[ \t]+(.+?)\s*$`)
	clauseRe  = regexp.MustCompile(`^((?:[A-Z]{1,4}\d+(?:\.\d+)*)|(?:\d+\.)+\d*|\([a-z]\)|\([0-9]+\))[.\)]?[ \t]+(.+)$`)
)

type Options struct {
	MaxBytes int
	MinBytes int
}

func (o Options) withDefaults() Options {
	if o.MaxBytes <= 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	if o.MinBytes <= 0 {
		o.MinBytes = DefaultMinBytes
	}
	return o
}

type Chunker struct {
	opt Options
}

func New(opt Options) *Chunker {
	return &Chunker{opt: opt.withDefaults()}
}

func (c *Chunker) Split(doc types.Document) []types.Chunk {
	text := doc.Text
	if text == "" {
		return nil
	}
	type section struct {
		path  []string
		start int
		end   int
	}
	var sections []section
	headingStack := make([]string, 6) // index = level-1
	depth := 0
	curPath := []string{}
	secStart := 0
	flush := func(end int) {
		if end > secStart {
			body := strings.TrimSpace(text[secStart:end])
			if body != "" {
				sections = append(sections, section{
					path:  types.CloneHeading(curPath),
					start: secStart,
					end:   end,
				})
			}
		}
	}

	offset := 0
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Split(scanLinesKeepNL)
	for sc.Scan() {
		line := sc.Text()
		lineStart := offset
		offset += len(line)
		trimmed := strings.TrimRight(line, "\r\n")
		if m := headingRe.FindStringSubmatch(trimmed); m != nil {
			flush(lineStart)
			level := len(m[1])
			title := strings.TrimSpace(m[2])
			if level > 6 {
				level = 6
			}
			headingStack[level-1] = title
			for i := level; i < 6; i++ {
				headingStack[i] = ""
			}
			curPath = headingPath(headingStack, level)
			depth = level
			_ = depth
			secStart = offset
			continue
		}
		if m := clauseRe.FindStringSubmatch(trimmed); m != nil {
			flush(lineStart)
			label := strings.TrimSpace(m[1])
			path := types.CloneHeading(curPath)
			path = append(path, label)
			curPath = path
			secStart = lineStart
			continue
		}
	}
	flush(len(text))

	var chunks []types.Chunk
	for _, s := range sections {
		chunks = append(chunks, c.splitSection(doc, text, s.path, s.start, s.end)...)
	}
	return mergeTiny(doc, chunks, c.opt.MinBytes)
}

func (c *Chunker) splitSection(doc types.Document, text string, path []string, start, end int) []types.Chunk {
	body := text[start:end]
	if len(strings.TrimSpace(body)) == 0 {
		return nil
	}
	if len(body) <= c.opt.MaxBytes {
		return []types.Chunk{makeChunk(doc, text, path, start, end)}
	}
	// Paragraph split on blank lines, then sentence fallback.
	var out []types.Chunk
	paraStart := start
	lastBreak := start
	inText := false
	for i := start; i < end; {
		r, size := utf8.DecodeRuneInString(text[i:])
		if r == '\n' {
			// blank line?
			j := i + size
			if j < end {
				r2, s2 := utf8.DecodeRuneInString(text[j:])
				if r2 == '\n' || r2 == '\r' {
					if inText && i-paraStart > 0 {
						out = append(out, c.splitOversized(doc, text, path, paraStart, i)...)
						inText = false
					}
					paraStart = j + s2
					lastBreak = paraStart
					i = paraStart
					continue
				}
			}
		}
		if !unicode.IsSpace(r) {
			inText = true
		}
		lastBreak = i + size
		i += size
	}
	if paraStart < end && strings.TrimSpace(text[paraStart:end]) != "" {
		out = append(out, c.splitOversized(doc, text, path, paraStart, end)...)
	}
	if len(out) == 0 && lastBreak > start {
		out = []types.Chunk{makeChunk(doc, text, path, start, end)}
	}
	return out
}

func (c *Chunker) splitOversized(doc types.Document, text string, path []string, start, end int) []types.Chunk {
	if end-start <= c.opt.MaxBytes {
		if strings.TrimSpace(text[start:end]) == "" {
			return nil
		}
		return []types.Chunk{makeChunk(doc, text, path, start, end)}
	}
	var out []types.Chunk
	chunkStart := start
	lastSentence := start
	lastSpace := start
	for i := start; i < end; {
		r, size := utf8.DecodeRuneInString(text[i:])
		if unicode.IsSpace(r) {
			lastSpace = i + size
		}
		if r == '.' || r == '!' || r == '?' {
			lastSentence = i + size
		}
		if i-chunkStart >= c.opt.MaxBytes {
			cut := lastSentence
			if cut <= chunkStart {
				cut = lastSpace
			}
			if cut <= chunkStart {
				cut = i
			}
			if strings.TrimSpace(text[chunkStart:cut]) != "" {
				out = append(out, makeChunk(doc, text, path, chunkStart, cut))
			}
			chunkStart = cut
			lastSentence = cut
			lastSpace = cut
		}
		i += size
	}
	if chunkStart < end && strings.TrimSpace(text[chunkStart:end]) != "" {
		out = append(out, makeChunk(doc, text, path, chunkStart, end))
	}
	return out
}

func makeChunk(doc types.Document, text string, path []string, start, end int) types.Chunk {
	for start < end && unicode.IsSpace(rune(text[start])) {
		start++
	}
	for end > start && unicode.IsSpace(rune(text[end-1])) {
		end--
	}
	span := types.Span{Start: start, End: end}
	return types.Chunk{
		ID:          types.NewChunkID(doc.TenantID, doc.ID, span),
		DocID:       doc.ID,
		TenantID:    doc.TenantID,
		Text:        text[start:end],
		Span:        span,
		HeadingPath: types.CloneHeading(path),
	}
}

func mergeTiny(doc types.Document, chunks []types.Chunk, minBytes int) []types.Chunk {
	if minBytes <= 0 || len(chunks) == 0 {
		return chunks
	}
	out := make([]types.Chunk, 0, len(chunks))
	var acc *types.Chunk
	flush := func() {
		if acc != nil {
			out = append(out, *acc)
			acc = nil
		}
	}
	for i := range chunks {
		ch := chunks[i]
		if acc == nil {
			cp := ch
			acc = &cp
			continue
		}
		same := headingEqual(acc.HeadingPath, ch.HeadingPath) && acc.DocID == ch.DocID
		if same && len(acc.Text) < minBytes {
			// Merge by extending span through original document text is not
			// available here; concatenate with a newline and keep the first
			// start / last end. IDs must be recomputed from the new span.
			merged := *acc
			merged.Text = acc.Text + "\n" + ch.Text
			merged.Span.End = ch.Span.End
			merged.ID = types.NewChunkID(doc.TenantID, doc.ID, merged.Span)
			acc = &merged
			continue
		}
		flush()
		cp := ch
		acc = &cp
	}
	flush()
	return out
}

func headingEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func headingPath(stack []string, level int) []string {
	var path []string
	for i := 0; i < level; i++ {
		if stack[i] != "" {
			path = append(path, stack[i])
		}
	}
	return path
}

// scanLinesKeepNL is like bufio.ScanLines but retains the newline bytes so
// offsets stay aligned with the original document.
func scanLinesKeepNL(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' {
			return i + 1, data[:i+1], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}
