package git

import (
	"strconv"
	"strings"
	"time"
)

const (
	recSep   = "\x1e"
	fieldSep = "\x1f"
	endSep   = "\x1d"
)

// ParseStatus parses `git status --porcelain=v2 --branch`.
func ParseStatus(out string) RepoStatus {
	st := RepoStatus{
		Branch: "HEAD",
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "# branch.oid "):
			oid := strings.TrimPrefix(line, "# branch.oid ")
			if oid == "(initial)" {
				st.Empty = true
			} else {
				st.HeadOID = oid
			}
		case strings.HasPrefix(line, "# branch.head "):
			head := strings.TrimPrefix(line, "# branch.head ")
			if head == "(detached)" {
				st.Detached = true
				if len(st.HeadOID) >= 7 {
					st.Branch = st.HeadOID[:7]
				} else {
					st.Branch = "detached"
				}
			} else {
				st.Branch = head
			}
		case strings.HasPrefix(line, "# branch.upstream "):
			st.Upstream = strings.TrimPrefix(line, "# branch.upstream ")
		case strings.HasPrefix(line, "# branch.ab "):
			ab := strings.TrimPrefix(line, "# branch.ab ")
			parts := strings.Fields(ab)
			for _, p := range parts {
				if strings.HasPrefix(p, "+") {
					st.Ahead, _ = strconv.Atoi(p[1:])
				} else if strings.HasPrefix(p, "-") {
					st.Behind, _ = strconv.Atoi(p[1:])
				}
			}
		case strings.HasPrefix(line, "1 "):
			// 1 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <path>
			fields := strings.SplitN(line, " ", 9)
			if len(fields) < 9 {
				continue
			}
			xy := fields[1]
			st.Files = append(st.Files, buildFileStatus(xy, fields[8], ""))
		case strings.HasPrefix(line, "2 "):
			// 2 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <X><score> <path>\t<origPath>
			fields := strings.SplitN(line, " ", 10)
			if len(fields) < 10 {
				continue
			}
			xy := fields[1]
			pathPair := strings.SplitN(fields[9], "\t", 2)
			path := pathPair[0]
			orig := ""
			if len(pathPair) == 2 {
				orig = pathPair[1]
			}
			st.Files = append(st.Files, buildFileStatus(xy, path, orig))
		case strings.HasPrefix(line, "u "):
			// Unmerged entry
			fields := strings.SplitN(line, " ", 11)
			if len(fields) < 11 {
				continue
			}
			st.Files = append(st.Files, FileStatus{
				Path:     fields[10],
				Code:     fields[1],
				Conflict: true,
				Staged:   true,
				Unstaged: true,
			})
		case strings.HasPrefix(line, "? "):
			path := strings.TrimPrefix(line, "? ")
			st.Files = append(st.Files, FileStatus{
				Path:      path,
				Code:      "?",
				Untracked: true,
			})
		}
	}
	return st
}

func buildFileStatus(xy, path, orig string) FileStatus {
	var x, y byte = '.', '.'
	if len(xy) >= 2 {
		x, y = xy[0], xy[1]
	}
	fs := FileStatus{
		Path:     path,
		OrigPath: orig,
		Staged:   x != '.' && x != '?',
		Unstaged: y != '.' && y != '?',
	}
	switch {
	case fs.Staged && fs.Unstaged:
		fs.Code = string(x) + string(y)
	case fs.Staged:
		fs.Code = string(x)
	case fs.Unstaged:
		fs.Code = string(y)
	default:
		fs.Code = "M"
	}
	return fs
}

// ParseLog parses git log output formatted with recSep, fieldSep, endSep and --numstat.
func ParseLog(out string) []Commit {
	if strings.TrimSpace(out) == "" {
		return nil
	}
	chunks := strings.Split(out, recSep)
	commits := make([]Commit, 0, len(chunks))
	for _, chunk := range chunks {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		parts := strings.SplitN(chunk, endSep, 2)
		header := strings.TrimSpace(parts[0])
		fields := strings.Split(header, fieldSep)
		if len(fields) < 8 {
			continue
		}
		dt, _ := time.Parse(time.RFC3339, fields[4])
		c := Commit{
			Hash:        fields[0],
			ShortHash:   fields[1],
			Author:      fields[2],
			AuthorEmail: fields[3],
			Date:        dt,
			Subject:     fields[5],
			Refs:        parseRefs(fields[6]),
		}
		if strings.TrimSpace(fields[7]) != "" {
			c.Parents = strings.Fields(fields[7])
		}
		if len(parts) == 2 {
			files, add, del := ParseNumstat(parts[1])
			c.Files = files
			c.Additions = add
			c.Deletions = del
		}
		commits = append(commits, c)
	}
	return commits
}

func parseRefs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	refs := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			refs = append(refs, p)
		}
	}
	return refs
}

// ParseNumstat parses `git ... --numstat` lines.
func ParseNumstat(out string) ([]FileChurn, int, int) {
	var files []FileChurn
	totalAdd, totalDel := 0, 0
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) < 3 {
			continue
		}
		path := normalizeRenamePath(fields[2])
		if fields[0] == "-" && fields[1] == "-" {
			files = append(files, FileChurn{
				Path:   path,
				Binary: true,
			})
			continue
		}
		add, errA := strconv.Atoi(fields[0])
		del, errD := strconv.Atoi(fields[1])
		if errA != nil || errD != nil {
			continue
		}
		files = append(files, FileChurn{
			Path:      path,
			Additions: add,
			Deletions: del,
		})
		totalAdd += add
		totalDel += del
	}
	return files, totalAdd, totalDel
}

// normalizeRenamePath simplifies "dir/{old => new}/file" or "old => new" into the destination path.
func normalizeRenamePath(p string) string {
	if !strings.Contains(p, " => ") {
		return p
	}
	if start := strings.Index(p, "{"); start >= 0 {
		if end := strings.Index(p[start:], "}"); end >= 0 {
			inner := p[start+1 : start+end]
			if _, after, ok := strings.Cut(inner, " => "); ok {
				return strings.ReplaceAll(p[:start]+after+p[start+end+1:], "//", "/")
			}
		}
	}
	if _, after, ok := strings.Cut(p, " => "); ok {
		return after
	}
	return p
}

// ParseBranches parses `git for-each-ref` output for local and remote refs.
func ParseBranches(out string) (local []BranchInfo, remote []BranchInfo) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, fieldSep)
		if len(fields) < 8 {
			continue
		}
		refName := fields[0]
		shortName := fields[1]
		if shortName == "origin/HEAD" || strings.HasSuffix(shortName, "/HEAD") {
			continue
		}
		dt, _ := time.Parse(time.RFC3339, fields[6])
		bi := BranchInfo{
			Name:      shortName,
			ShortHash: fields[2],
			Upstream:  fields[3],
			Track:     strings.Trim(fields[4], "[]"),
			IsHead:    fields[5] == "*",
			IsRemote:  strings.HasPrefix(refName, "refs/remotes/"),
			Date:      dt,
			Subject:   fields[7],
		}
		if bi.IsRemote {
			remote = append(remote, bi)
		} else {
			local = append(local, bi)
		}
	}
	return local, remote
}

// ParseTags parses `git for-each-ref` output for refs/tags.
func ParseTags(out string) []TagInfo {
	var tags []TagInfo
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, fieldSep)
		if len(fields) < 4 {
			continue
		}
		dt, _ := time.Parse(time.RFC3339, fields[2])
		tags = append(tags, TagInfo{
			Name:      fields[0],
			ShortHash: fields[1],
			Date:      dt,
			Subject:   fields[3],
		})
	}
	return tags
}

// ParseUnifiedDiff splits raw unified diff output into per-file DiffFile structs.
func ParseUnifiedDiff(raw string) ([]DiffFile, int, int) {
	if strings.TrimSpace(raw) == "" {
		return nil, 0, 0
	}
	var files []DiffFile
	var current *DiffFile
	totalAdd, totalDel := 0, 0
	inHeader := false

	flush := func() {
		if current != nil {
			files = append(files, *current)
			current = nil
		}
	}

	lines := strings.Split(raw, "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
			oldP, newP := parseDiffHeaderPaths(line)
			current = &DiffFile{
				OldPath: oldP,
				Path:    newP,
				Status:  "M",
				Lines:   []string{line},
			}
			inHeader = true
			continue
		}
		if current == nil {
			continue
		}
		current.Lines = append(current.Lines, line)
		if inHeader {
			switch {
			case strings.HasPrefix(line, "new file mode "):
				current.Status = "A"
			case strings.HasPrefix(line, "deleted file mode "):
				current.Status = "D"
			case strings.HasPrefix(line, "rename from "):
				current.Status = "R"
				current.OldPath = strings.TrimPrefix(line, "rename from ")
			case strings.HasPrefix(line, "rename to "):
				current.Status = "R"
				current.Path = strings.TrimPrefix(line, "rename to ")
			case strings.HasPrefix(line, "Binary files ") || strings.HasPrefix(line, "GIT binary patch"):
				current.Binary = true
			case strings.HasPrefix(line, "@@ "):
				inHeader = false
			}
			continue
		}
		if strings.HasPrefix(line, "@@ ") {
			continue
		}
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			current.Additions++
			totalAdd++
		} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
			current.Deletions++
			totalDel++
		}
	}
	flush()
	return files, totalAdd, totalDel
}

func parseDiffHeaderPaths(line string) (oldPath, newPath string) {
	rest := strings.TrimPrefix(line, "diff --git ")
	// Typical format: a/foo/bar b/foo/bar
	if idx := strings.Index(rest, " b/"); idx >= 0 {
		oldPath = strings.TrimPrefix(rest[:idx], "a/")
		newPath = strings.TrimPrefix(rest[idx+1:], "b/")
		return unquoteGitPath(oldPath), unquoteGitPath(newPath)
	}
	fields := strings.Fields(rest)
	if len(fields) >= 2 {
		return strings.TrimPrefix(fields[0], "a/"), strings.TrimPrefix(fields[1], "b/")
	}
	return rest, rest
}

func unquoteGitPath(p string) string {
	if len(p) >= 2 && p[0] == '"' && p[len(p)-1] == '"' {
		if s, err := strconv.Unquote(p); err == nil {
			return strings.TrimPrefix(strings.TrimPrefix(s, "a/"), "b/")
		}
	}
	return p
}

// ParseCommitMeta parses the metadata header produced by LoadCommitDetail.
func ParseCommitMeta(out string) (CommitDetail, error) {
	var d CommitDetail
	trimmed := strings.TrimSpace(out)
	trimmed = strings.TrimPrefix(trimmed, recSep)
	parts := strings.SplitN(trimmed, endSep, 2)
	fields := strings.Split(parts[0], fieldSep)
	if len(fields) < 11 {
		return d, ErrNotARepo
	}
	authorDate, _ := time.Parse(time.RFC3339, fields[4])
	commitDate, _ := time.Parse(time.RFC3339, fields[6])
	d.Hash = fields[0]
	d.ShortHash = fields[1]
	d.Author = fields[2]
	d.AuthorEmail = fields[3]
	d.AuthorDate = authorDate
	d.Committer = fields[5]
	d.CommitDate = commitDate
	d.Refs = parseRefs(fields[7])
	if strings.TrimSpace(fields[8]) != "" {
		d.Parents = strings.Fields(fields[8])
	}
	d.Subject = fields[9]
	d.Body = strings.TrimSpace(fields[10])
	if len(parts) == 2 {
		d.StatSummary = strings.TrimSpace(parts[1])
	}
	return d, nil
}
