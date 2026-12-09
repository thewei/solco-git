package nativeui

/**
 * [INPUT]: s.git.commits（图谱已读入的提交：哈希、说明首行、作者、时间、指向它的分支 / 标签）、quick_search.go 的 quickCommitRow / quickCommitRowFor、quick_scope.go 的 quickHashPrefix、commit_time.go 的 gdCommitStamp
 * [OUTPUT]: quickCommitHits：在已读入的提交里按"每个词都要在某个字段里出现"找——哈希前缀（≥4 位十六进制）、说明、作者、分支 / 标签名、提交日期（2026-12-09 15:04 的写法）；"#abc" 只按哈希、"@ann" 只按作者；哈希前缀命中排最前，其余新的在前；命中的分支 / 标签名记在行上，供行里标出
 * [POS]: 取代让 Git 在整张历史里 --grep 的做法（2026-12-09 用户："提交不是一直准备好了吗？只是搜说明等已有的信息，为什么还这么慢；深层的可以不搜索"）：去掉 220 ms 的去抖和两三次 git log，按键即出结果；代价是只搜图谱已读入的那一段（默认最新 200 条，随"加载更多"变多），页脚如实写出搜了多少条
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"sort"
	"strings"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

// quickCommitHits lists the commits that answer query, at most limit of them,
// and how many answered in all. A "#" scope looks at hashes only, an "@" scope
// at authors only; otherwise every word must occur in the hash (as a prefix),
// the subject, the author, a ref name or the date of the same commit. A commit
// whose hash starts with the whole query comes first, the rest newest first.
func quickCommitHits(commits []gitworkbench.CommitInfo, query string, limit int) (rows []quickCommitRow, total int) {
	q := strings.TrimSpace(query)
	hashes, authors, text := true, true, true
	switch {
	case strings.HasPrefix(q, "#"):
		q, authors, text = strings.TrimSpace(q[1:]), false, false
	case strings.HasPrefix(q, "@"):
		q, hashes, text = strings.TrimSpace(q[1:]), false, false
	}
	words := strings.Fields(strings.ToLower(q))
	if len(words) == 0 {
		return nil, 0
	}
	lowerQ := strings.ToLower(q)
	exactAsked := hashes && len(words) == 1 && quickHashPrefix(q)

	var exact, rest []quickCommitRow
	for _, cm := range commits {
		subject, author := strings.ToLower(cm.Subject), strings.ToLower(cm.Author)
		var stamp string
		if text {
			stamp = strings.ToLower(gdCommitStamp(cm.Time))
		}
		var ref string
		var refHL [][2]int
		ok := true
		if !hashes && !text { // @: the whole phrase is an author's name
			ok = strings.Contains(author, lowerQ)
		} else {
			for _, w := range words {
				if hashes && len(w) >= 4 && strings.HasPrefix(cm.Hash, w) {
					continue
				}
				if !text && !authors {
					ok = false // # : only a hash prefix counts
					break
				}
				if authors && strings.Contains(author, w) || text && (strings.Contains(subject, w) || quickDateLike(w) && strings.Contains(stamp, w)) {
					continue
				}
				if text {
					if name, hl := quickRefNamed(cm.Refs, w); name != "" {
						ref, refHL = name, hl
						continue
					}
				}
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		total++
		row := quickCommitRowFor(cm, query)
		if ref != "" && len(row.subjectHL) == 0 && len(row.authorHL) == 0 {
			row.ref, row.refHL = ref, refHL // the ref is what made it a hit: show it
		}
		if exactAsked && strings.HasPrefix(cm.Hash, strings.ToLower(q)) {
			exact = append(exact, row)
		} else {
			rest = append(rest, row)
		}
	}
	sort.SliceStable(rest, func(i, j int) bool { return rest[i].c.Time.After(rest[j].c.Time) })
	rows = append(exact, rest...)
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, total
}

// quickRefNamed is the first of refs whose name contains word (any case), with
// the marks of where.
func quickRefNamed(refs []gitworkbench.CommitRef, word string) (string, [][2]int) {
	for _, r := range refs {
		if strings.Contains(strings.ToLower(r.Name), word) {
			return r.Name, textMatchRanges(r.Name, word)
		}
	}
	return "", nil
}

// quickDateLike is whether a word reads as part of a date or a time (2026-12,
// 12-09, 15:04) — a bare number is far likelier a part of the subject, so only
// these are matched against the commit date.
func quickDateLike(word string) bool {
	return word != "" && word[0] >= '0' && word[0] <= '9' && strings.ContainsAny(word, "-:")
}
