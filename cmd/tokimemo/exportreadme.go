package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	defaultReadmeBranch = "main"
)

func detectGitHubRepo(root string) string {
	data, err := os.ReadFile(filepath.Join(root, ".git", "config"))
	if err != nil {
		return ""
	}
	inOrigin := false
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			inOrigin = strings.EqualFold(line, `[remote "origin"]`)
			continue
		}
		if !inOrigin || !strings.HasPrefix(line, "url") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		u := strings.TrimSpace(parts[1])
		u = strings.TrimSuffix(u, ".git")
		if idx := strings.LastIndex(u, ":"); idx >= 0 && !strings.Contains(u, "://") {
			slug := strings.Trim(u[idx+1:], "/")
			if strings.Count(slug, "/") == 1 {
				return slug
			}
		}
		if idx := strings.Index(u, "github.com/"); idx >= 0 {
			slug := strings.Trim(u[idx+len("github.com/"):], "/")
			if strings.Count(slug, "/") == 1 {
				return slug
			}
		}
	}
	return ""
}

var (
	mdImagePattern   = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)\)`)
	mdLinkPattern    = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
	mdAutoURLPattern = regexp.MustCompile(`<(https?://[^>\s]+)>`)
	mdBoldPattern    = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdItalicPattern  = regexp.MustCompile(`\*([^*\n]+)\*`)
	mdCodePattern    = regexp.MustCompile("`([^`\\n]+)`")
	mdSepCellPattern = regexp.MustCompile(`^:?-+:?$`)
)

func resolveRawURL(repo, branch, target string) string {
	if strings.Contains(target, "://") || strings.HasPrefix(target, "#") {
		return target
	}
	clean := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(target)), "./")
	return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s", repo, branch, clean)
}

func resolveBlobURL(repo, branch, target string) string {
	if strings.Contains(target, "://") || strings.HasPrefix(target, "#") {
		return target
	}
	clean := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(target)), "./")
	return fmt.Sprintf("https://github.com/%s/blob/%s/%s", repo, branch, clean)
}

// renderRawMarkdown rewrites relative image paths to GitHub raw URLs and
// relative repository links to GitHub blob URLs while keeping the original
// Markdown structure intact.
func renderRawMarkdown(src, repo, branch string) string {
	lines := strings.Split(src, "\n")
	inCode := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		line = mdImagePattern.ReplaceAllStringFunc(line, func(m string) string {
			sub := mdImagePattern.FindStringSubmatch(m)
			return fmt.Sprintf("![%s](%s)", sub[1], resolveRawURL(repo, branch, sub[2]))
		})
		line = replaceNonImageLinks(line, func(label, target string) string {
			return fmt.Sprintf("[%s](%s)", label, resolveBlobURL(repo, branch, target))
		})
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

func replaceNonImageLinks(line string, fn func(label, target string) string) string {
	idxs := mdLinkPattern.FindAllStringSubmatchIndex(line, -1)
	if len(idxs) == 0 {
		return line
	}
	var out strings.Builder
	pos := 0
	for _, m := range idxs {
		if m[0] > 0 && line[m[0]-1] == '!' {
			continue
		}
		out.WriteString(line[pos:m[0]])
		label := line[m[2]:m[3]]
		target := line[m[4]:m[5]]
		out.WriteString(fn(label, target))
		pos = m[1]
	}
	out.WriteString(line[pos:])
	return out.String()
}

func splitMarkdownTableRow(line string) ([]string, bool) {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "|") || !strings.HasSuffix(t, "|") {
		return nil, false
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(t, "|"), "|")
	parts := strings.Split(inner, "|")
	cells := make([]string, len(parts))
	for i, p := range parts {
		cells[i] = strings.TrimSpace(p)
	}
	return cells, true
}

func isMarkdownTableSeparator(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if !mdSepCellPattern.MatchString(c) {
			return false
		}
	}
	return true
}

func isEmptyRow(cells []string) bool {
	for _, c := range cells {
		if c != "" {
			return false
		}
	}
	return true
}

func inlineMarkdownToBBCode(line, repo, branch string) string {
	line = mdImagePattern.ReplaceAllStringFunc(line, func(m string) string {
		sub := mdImagePattern.FindStringSubmatch(m)
		return fmt.Sprintf("[img]%s[/img]", resolveRawURL(repo, branch, sub[2]))
	})
	line = replaceNonImageLinks(line, func(label, target string) string {
		return fmt.Sprintf("[url=%s]%s[/url]", resolveBlobURL(repo, branch, target), label)
	})
	line = mdAutoURLPattern.ReplaceAllString(line, "[url]$1[/url]")
	line = mdBoldPattern.ReplaceAllString(line, "[b]$1[/b]")
	line = mdItalicPattern.ReplaceAllString(line, "[i]$1[/i]")
	line = mdCodePattern.ReplaceAllString(line, "[b]$1[/b]")
	return line
}

// renderBBCode converts README Markdown into forum-compatible BBCode with
// absolute GitHub raw image links and blob documentation links.
func renderBBCode(src, repo, branch string) string {
	lines := strings.Split(strings.TrimRight(src, "\n"), "\n")
	var out []string
	inCode := false
	inList := false
	closeList := func() {
		if inList {
			out = append(out, "[/list]")
			inList = false
		}
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			closeList()
			if !inCode {
				inCode = true
				out = append(out, "[quote]")
			} else {
				inCode = false
				out = append(out, "[/quote]")
			}
			continue
		}
		if inCode {
			out = append(out, "[b][i]"+line+"[/i][/b]")
			continue
		}
		if _, ok := splitMarkdownTableRow(line); ok {
			closeList()
			var tableRows [][]string
			for ; i < len(lines); i++ {
				row, rok := splitMarkdownTableRow(lines[i])
				if !rok {
					i--
					break
				}
				tableRows = append(tableRows, row)
			}
			var header []string
			bodyStart := 0
			if len(tableRows) >= 2 && isMarkdownTableSeparator(tableRows[1]) {
				if !isEmptyRow(tableRows[0]) {
					header = tableRows[0]
				}
				bodyStart = 2
			}
			out = append(out, "[table]")
			if len(header) > 0 {
				var cellsOut strings.Builder
				for _, h := range header {
					cellsOut.WriteString("[th]")
					cellsOut.WriteString(inlineMarkdownToBBCode(h, repo, branch))
					cellsOut.WriteString("[/th]")
				}
				out = append(out, "[tr]"+cellsOut.String()+"[/tr]")
			}
			for _, row := range tableRows[bodyStart:] {
				if isEmptyRow(row) {
					continue
				}
				var cellsOut strings.Builder
				for _, cell := range row {
					cellsOut.WriteString("[td]")
					cellsOut.WriteString(inlineMarkdownToBBCode(cell, repo, branch))
					cellsOut.WriteString("[/td]")
				}
				out = append(out, "[tr]"+cellsOut.String()+"[/tr]")
			}
			out = append(out, "[/table]")
			continue
		}
		if strings.HasPrefix(trimmed, "- ") {
			if !inList {
				out = append(out, "[list]")
				inList = true
			}
			out = append(out, "[*]"+inlineMarkdownToBBCode(strings.TrimPrefix(trimmed, "- "), repo, branch))
			continue
		}
		closeList()
		switch {
		case strings.HasPrefix(trimmed, "### "):
			out = append(out, "[b]"+inlineMarkdownToBBCode(strings.TrimPrefix(trimmed, "### "), repo, branch)+"[/b]")
		case strings.HasPrefix(trimmed, "## "):
			out = append(out, "[size=4][b]"+inlineMarkdownToBBCode(strings.TrimPrefix(trimmed, "## "), repo, branch)+"[/b][/size]")
		case strings.HasPrefix(trimmed, "# "):
			out = append(out, "[size=5][b]"+inlineMarkdownToBBCode(strings.TrimPrefix(trimmed, "# "), repo, branch)+"[/b][/size]")
		case trimmed == "":
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
		default:
			out = append(out, inlineMarkdownToBBCode(line, repo, branch))
		}
	}
	closeList()
	if inCode {
		out = append(out, "[/quote]")
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n"
}

func cmdExportReadme(root string, args []string) error {
	fs := flag.NewFlagSet("export-readme", flag.ContinueOnError)
	fs.SetOutput(commandOutput)
	repo := fs.String("repo", detectGitHubRepo(root), "GitHub org/repo slug for raw image and blob links")
	branch := fs.String("branch", defaultReadmeBranch, "GitHub branch name for raw image and blob links")
	outDir := fs.String("out", filepath.Join(root, ".local", "public_docs"), "Output directory for exported README formats")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: tokimemo export-readme [--repo ORG/REPO] [--branch BRANCH] [--out DIR]")
	}
	r := strings.Trim(*repo, "/")
	b := strings.Trim(*branch, "/")
	if strings.Count(r, "/") != 1 || r == "" || b == "" {
		return errors.New("export-readme: --repo must be ORG/REPO and --branch must be nonempty")
	}
	rawBytes, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		return fmt.Errorf("export-readme: read README.md: %w", err)
	}
	src := string(rawBytes)
	mdOut := renderRawMarkdown(src, r, b)
	bbOut := renderBBCode(src, r, b)
	if err := os.MkdirAll(*outDir, 0755); err != nil {
		return fmt.Errorf("export-readme: mkdir %s: %w", *outDir, err)
	}
	mdPath := filepath.Join(*outDir, "README.raw.md")
	bbPath := filepath.Join(*outDir, "README.bbcode")
	if err := os.WriteFile(mdPath, []byte(mdOut), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(bbPath, []byte(bbOut), 0644); err != nil {
		return err
	}
	say("Markdown", mdPath)
	say("BBCode", bbPath)
	return nil
}
