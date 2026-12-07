package postgresql

import (
	"bytes"
	"sort"
	"strings"

	nodes "github.com/pganalyze/pg_query_go/v6"
	"github.com/sqlc-dev/sqlc/internal/sql/ast"
)

// CommentsDispatcher attaches comments to source elements using the rules of
// protobuf SourceCodeInfo. A comment on the same line after a token is the
// trailing comment of the element that owns that token. Comments on their own
// lines belong to the next token: the paragraph directly above it is leading
// and earlier paragraphs are detached. The paragraph directly after a token is
// its trailing comment when it is followed by an empty line or the end of the
// scope (")", ";" or the end of the file) instead of directly by the next token.
type CommentsDispatcher struct {
	contents  string
	locations *SourceLocations
	// tokens holds every scanned token except comments.
	tokens []*nodes.ScanToken
	// leading is keyed by the index in tokens of the token the comments precede.
	leading map[int]leadingComments
	// trailing is keyed by the index in tokens of the token the comment follows.
	trailing map[int]string
}

type leadingComments struct {
	detached []string
	leading  string
}

func (d *CommentsDispatcher) Contents(loc, len int) string {
	return d.contents[loc : loc+len]
}

// StmtLen is 0 for a final statement without a trailing semicolon.
func (d *CommentsDispatcher) statementTokens(stmt *nodes.RawStmt) []*nodes.ScanToken {
	end := int32(len(d.contents))
	if stmt.StmtLen > 0 {
		end = stmt.StmtLocation + stmt.StmtLen
	}
	first := sort.Search(len(d.tokens), func(i int) bool {
		return d.tokens[i].Start >= stmt.StmtLocation
	})
	last := sort.Search(len(d.tokens), func(i int) bool {
		return d.tokens[i].Start >= end
	})
	return d.tokens[first:last]
}

// RawStmt.StmtLocation points right after the previous statement, ahead of any
// comments, so the statement starts at its first token.
func (d *CommentsDispatcher) StatementStart(stmt *nodes.RawStmt) int32 {
	if tokens := d.statementTokens(stmt); len(tokens) != 0 {
		return tokens[0].Start
	}
	return stmt.StmtLocation
}

func (d *CommentsDispatcher) StringLiteralLocations(stmt *nodes.RawStmt) []int32 {
	var locs []int32
	for _, token := range d.statementTokens(stmt) {
		switch token.Token {
		case nodes.Token_SCONST, nodes.Token_USCONST:
			locs = append(locs, token.Start)
		}
	}
	return locs
}

func (d *CommentsDispatcher) SourceLocationWithComments(offset int32) *ast.SourceLocation {
	loc := d.locations.GetSourceLocation(offset)

	first := sort.Search(len(d.tokens), func(i int) bool { return d.tokens[i].End > offset })
	if first == len(d.tokens) {
		return loc
	}

	if c, ok := d.leading[first]; ok {
		loc.LeadingComments = c.leading
		loc.LeadingDetachedComments = c.detached
	}
	loc.TrailingComments = d.trailingComment(first)

	return loc
}

// trailingComment returns the first same-line comment that follows a token
// owned by the element starting at tokens[first]. An element owns the tokens
// outside any parentheses it opens, plus the parentheses themselves, up to its
// own terminating "," or ";" or the unmatched ")" of the enclosing list.
func (d *CommentsDispatcher) trailingComment(first int) string {
	depth := 0
	for i := first; i < len(d.tokens); i++ {
		outer := depth
		switch d.tokens[i].Token {
		case nodes.Token_ASCII_40:
			depth++
		case nodes.Token_ASCII_41:
			depth--
			if depth < 0 {
				return ""
			}
		}
		if outer == 0 || depth == 0 {
			if text, ok := d.trailing[i]; ok {
				return text
			}
			if depth == 0 && (d.tokens[i].Token == nodes.Token_ASCII_44 || d.tokens[i].Token == nodes.Token_ASCII_59) {
				return ""
			}
		}
	}
	return ""
}

type Comment struct {
	Start int32
	End   int32
	Text  string
}

func scanLines(data []byte, eof bool) (int, []byte, error) {
	if eof && len(data) == 0 {
		return 0, nil, nil
	}
	if p := bytes.IndexByte(data, '\n'); p >= 0 {
		return p + 1, data[0 : p+1], nil
	}
	if eof {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// commentText strips the comment delimiters. Continuation lines of a block
// comment lose their indentation and one leading "*", like protoc does.
func commentText(raw string) string {
	if strings.HasPrefix(raw, "--") {
		return strings.TrimRight(raw[2:], "\r\n")
	}
	body := strings.TrimSuffix(strings.TrimPrefix(raw, "/*"), "*/")
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	for i := 1; i < len(lines); i++ {
		lines[i] = strings.TrimPrefix(strings.TrimLeft(lines[i], " \t"), "*")
	}
	return strings.Join(lines, "\n")
}

// hasBlankLine reports whether s spans more than one line break, which means
// at least one empty line lies between the text before and after it.
func hasBlankLine(s string) bool {
	return strings.Count(s, "\n") >= 2
}

func newCommentDispatcher(contents string, locations *SourceLocations) (*CommentsDispatcher, error) {
	result, err := ParseScan(contents)
	if err != nil {
		pErr := normalizeErr(err)
		return nil, pErr
	}

	d := &CommentsDispatcher{
		contents:  contents,
		locations: locations,
		leading:   map[int]leadingComments{},
		trailing:  map[int]string{},
	}

	// paragraphs are runs of own-line comments without an empty line between them.
	var paragraphs [][]*Comment
	// afterPrev is true when the first paragraph starts on the line after the
	// previous token or its same-line comment, with no empty line between.
	var afterPrev bool
	// prevEnd is the end of the previous token or of its same-line comment.
	var prevEnd int32

	// flush assigns the pending paragraphs. next is nil at the end of the file.
	// Like protoc, the first paragraph is the trailing comment of the previous
	// token when it follows that token directly and is not followed directly by
	// the next token. The paragraph directly above the next token is its
	// leading comment, and all other paragraphs are detached.
	flush := func(next *nodes.ScanToken) {
		if len(paragraphs) == 0 {
			return
		}
		texts := make([]string, 0, len(paragraphs))
		for _, p := range paragraphs {
			lines := make([]string, 0, len(p))
			for _, c := range p {
				lines = append(lines, c.Text)
			}
			texts = append(texts, strings.Join(lines, "\n"))
		}
		lastEnd := paragraphs[len(paragraphs)-1]
		nextStart := int32(len(contents))
		endOfScope := next == nil
		if next != nil {
			nextStart = next.Start
			endOfScope = next.Token == nodes.Token_ASCII_41 || next.Token == nodes.Token_ASCII_59
		}
		separated := hasBlankLine(contents[lastEnd[len(lastEnd)-1].End:nextStart])
		paragraphs = nil

		if n := len(d.tokens); n != 0 && afterPrev && (len(texts) > 1 || separated || endOfScope) {
			if prev, ok := d.trailing[n-1]; ok {
				d.trailing[n-1] = prev + "\n" + texts[0]
			} else {
				d.trailing[n-1] = texts[0]
			}
			texts = texts[1:]
		}
		if len(texts) == 0 {
			return
		}
		var lc leadingComments
		if separated || endOfScope {
			lc.detached = texts
		} else {
			lc.detached = texts[:len(texts)-1]
			lc.leading = texts[len(texts)-1]
		}
		d.leading[len(d.tokens)] = lc
	}

	for _, token := range result.Tokens {
		switch token.Token {
		case nodes.Token_SQL_COMMENT, nodes.Token_C_COMMENT:
			raw := contents[token.Start:token.End]
			c := &Comment{
				Start: token.Start,
				End:   token.Start + int32(len(strings.TrimRight(raw, "\r\n"))),
				Text:  commentText(raw),
			}

			if n := len(d.tokens); n != 0 && !strings.Contains(contents[d.tokens[n-1].End:c.Start], "\n") {
				// A block comment followed by more text on its line does not
				// clearly belong to either neighbour.
				rest, _, _ := strings.Cut(contents[c.End:], "\n")
				if _, seen := d.trailing[n-1]; !seen && strings.TrimSpace(rest) == "" {
					d.trailing[n-1] = c.Text
					prevEnd = c.End
				}
				continue
			}

			if n := len(paragraphs); n != 0 {
				last := paragraphs[n-1]
				if !hasBlankLine(contents[last[len(last)-1].End:c.Start]) {
					paragraphs[n-1] = append(last, c)
					continue
				}
			} else {
				afterPrev = !hasBlankLine(contents[prevEnd:c.Start])
			}
			paragraphs = append(paragraphs, []*Comment{c})
		default:
			flush(token)
			d.tokens = append(d.tokens, token)
			prevEnd = token.End
		}
	}
	flush(nil)

	return d, nil
}
