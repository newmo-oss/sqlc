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
// and earlier paragraphs are detached.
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
				}
				continue
			}

			if n := len(paragraphs); n != 0 {
				last := paragraphs[n-1]
				if !hasBlankLine(contents[last[len(last)-1].End:c.Start]) {
					paragraphs[n-1] = append(last, c)
					continue
				}
			}
			paragraphs = append(paragraphs, []*Comment{c})
		default:
			if n := len(paragraphs); n != 0 {
				var texts []string
				for _, p := range paragraphs {
					var lines []string
					for _, c := range p {
						lines = append(lines, c.Text)
					}
					texts = append(texts, strings.Join(lines, "\n"))
				}
				last := paragraphs[n-1]
				var lc leadingComments
				if hasBlankLine(contents[last[len(last)-1].End:token.Start]) {
					lc.detached = texts
				} else {
					lc.detached = texts[:n-1]
					lc.leading = texts[n-1]
				}
				d.leading[len(d.tokens)] = lc
				paragraphs = nil
			}
			d.tokens = append(d.tokens, token)
		}
	}

	return d, nil
}
