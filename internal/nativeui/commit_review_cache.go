package nativeui

/**
 * [INPUT]: git_review_load.go 的 reviewCommitVs（提交审阅的唯一加载口）、sidebar.go 的提交行（悬停预读）、gitworkbench.Runner 的 ReadCommitReview（一个提交 5 个进程）/ CompareCommits / CompareToWorktree / StashSnapshot（只读，可并发）
 * [OUTPUT]: 对外提供提交审阅的读取（commitParts；commitReaderFor 按场景选读法：单个提交走 ReadCommitReview，比较与储藏走快照 + 说明 + 元数据三路并行）、按 (仓库, 哈希) 记住最近读过的提交（commitReadCache：提交不可变，命中就是秒开；按字节与条数双封顶，只记单个提交本身）、预读（prefetchCommit：悬停停留一会儿、方向键走过时沿行进方向提前读 3 条 + 身后 1 条；正在读的不重复起，用户点到正在预读的提交时等它落地而不是再读一遍）
 * [POS]: 2026-12-09 用户报告"看 commit 有一小段加载期，Fork 是秒开"：原来每点一个提交串行起 5～7 个 git 进程且每次重读。现在 = 更少的进程（gitkit）+ 并行 + 记住 + 提前读。缓存只在 UI 线程上读写（结果经 applyOnUI 落地），预读最多同时 3 个
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

const (
	// commitCacheSize and commitCacheBytes bound what is remembered: a
	// snapshot carries its patches (the runner allows up to 64 MiB for one),
	// so the memory is capped as well as the count.
	commitCacheSize  = 32
	commitCacheBytes = 48 << 20
	// commitPrefetchMax is how many background reads run at once.
	commitPrefetchMax = 3
	// commitHoverDwell is how long the pointer rests on a commit row before it
	// is read ahead (a pointer passing over rows reads nothing).
	commitHoverDwell = 90 * time.Millisecond
)

// commitParts is what one commit's review is made of.
type commitParts struct {
	snap *gitworkbench.ChangesSnapshot
	meta *gitworkbench.CommitInfo
	body string
	err  error
}

// bytes is a rough size: the patches and their parsed hunks.
func (p commitParts) bytes() int {
	n := len(p.body) + 1024
	if p.snap != nil {
		for i := range p.snap.Files {
			n += 2*len(p.snap.Files[i].Patch) + 512
		}
	}
	return n
}

// commitReadCache remembers the most recently read commits, newest last.
type commitReadCache struct {
	order    []string
	parts    map[string]commitParts
	size     int
	inflight map[string]bool
	// was is the commit reviewed before the current one (the direction of
	// travel); hover the commit row the pointer rests on.
	was, hover string
}

func commitCacheKey(root, hash string) string { return root + "\x00" + hash }

func (cc *commitReadCache) get(root, hash string) (commitParts, bool) {
	p, ok := cc.parts[commitCacheKey(root, hash)]
	return p, ok
}

func (cc *commitReadCache) put(root, hash string, p commitParts) {
	if cc.parts == nil {
		cc.parts = map[string]commitParts{}
	}
	key := commitCacheKey(root, hash)
	if old, ok := cc.parts[key]; ok {
		cc.size -= old.bytes()
	} else {
		cc.order = append(cc.order, key)
	}
	cc.parts[key] = p
	cc.size += p.bytes()
	// The newest is always kept, however large.
	for len(cc.order) > 1 && (len(cc.order) > commitCacheSize || cc.size > commitCacheBytes) {
		cc.size -= cc.parts[cc.order[0]].bytes()
		delete(cc.parts, cc.order[0])
		cc.order = cc.order[1:]
	}
}

// commitReader reads one commit's review parts; it blocks, so it runs off the
// UI lane.
type commitReader func(root, hash string) commitParts

// commitReaderFor picks how the commit under review is read. A plain commit
// is one gitkit call; a comparison or a stash reads its snapshot its own way,
// with the message and metadata beside it.
func (s *Shell) commitReaderFor(hash string, compare bool, base string) commitReader {
	r := s.git.runner
	switch {
	case base != "":
		return readPartsWith(r, func(ctx context.Context, root, hash string) (*gitworkbench.ChangesSnapshot, error) {
			return r.CompareCommits(ctx, root, base, hash)
		})
	case compare:
		return readPartsWith(r, r.CompareToWorktree)
	case slices.ContainsFunc(s.git.stashes, func(st gitworkbench.Stash) bool { return st.Hash == hash }):
		// A stash reads as a whole: tracked changes plus untracked files.
		return readPartsWith(r, r.StashSnapshot)
	}
	return plainCommitReader(r)
}

// plainCommitReader reads one commit with ReadCommitReview.
func plainCommitReader(r *gitworkbench.Runner) commitReader {
	return func(root, hash string) commitParts {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout*2)
		defer cancel()
		rv, err := r.ReadCommitReview(ctx, root, hash)
		p := commitParts{err: err}
		if rv != nil {
			p.snap, p.meta, p.body = rv.Snapshot, rv.Info, rv.Message
		}
		return p
	}
}

// readPartsWith reads a snapshot made by snapshot, and the message and
// metadata beside it, all at once. A failed snapshot is the read's error; a
// missing message or metadata only leaves that part empty.
func readPartsWith(runner *gitworkbench.Runner, snapshot func(ctx context.Context, root, hash string) (*gitworkbench.ChangesSnapshot, error)) commitReader {
	return func(root, hash string) commitParts {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout*2)
		defer cancel()
		var p commitParts
		var wg sync.WaitGroup
		wg.Add(3)
		go func() { defer wg.Done(); p.snap, p.err = snapshot(ctx, root, hash) }()
		go func() { defer wg.Done(); p.body, _ = runner.CommitMessage(ctx, root, hash) }()
		go func() {
			defer wg.Done()
			if found, err := runner.CommitByHash(ctx, root, hash); err == nil {
				p.meta = found
			}
		}()
		wg.Wait()
		return p
	}
}

// prefetchCommit reads one plain commit in the background unless it is
// remembered or already being read. Called on the UI lane.
func (s *Shell) prefetchCommit(hash string) {
	if s.git == nil || s.git.runner == nil || s.git.root == "" || hash == "" {
		return
	}
	cc := &s.commitCache
	if cc.inflight == nil {
		cc.inflight = map[string]bool{}
	}
	root := s.git.root
	key := commitCacheKey(root, hash)
	if _, ok := cc.parts[key]; ok || cc.inflight[key] || len(cc.inflight) >= commitPrefetchMax {
		return
	}
	cc.inflight[key] = true
	read := s.commitReaderFor(hash, false, "")
	go func() {
		p := read(root, hash)
		s.applyOnUI(func() { s.commitLanded(root, hash, p) })
	}()
}

// commitLanded takes a finished read: remembered when it worked, shown when
// the user is waiting for it, and — when it is the commit on screen — the
// start of the next reads ahead.
func (s *Shell) commitLanded(root, hash string, p commitParts) {
	cc := &s.commitCache
	delete(cc.inflight, commitCacheKey(root, hash))
	if p.err == nil && p.snap != nil {
		cc.put(root, hash, p) // kept even if the user has moved on
	}
	if s.git != nil && s.git.root == root && s.waitingForCommit(hash) {
		s.showCommitParts(hash, true, p)
	}
}

// waitingForCommit is whether the review is a plain read of hash that has
// not arrived.
func (s *Shell) waitingForCommit(hash string) bool {
	g := s.git
	return g != nil && g.source == gdSourceCommit && g.commitHash == hash && !g.compare && g.pairBase == "" && g.commitSnap == nil
}

// prefetchAhead reads what the keyboard will want next: three commits in the
// direction the review has been moving (down the list at first) and one behind.
func (s *Shell) prefetchAhead(hash string) {
	if s.git == nil {
		return
	}
	at := slices.IndexFunc(s.git.commits, func(c gitworkbench.CommitInfo) bool { return c.Hash == hash })
	if at < 0 {
		return
	}
	dir := 1
	if prev := slices.IndexFunc(s.git.commits, func(c gitworkbench.CommitInfo) bool { return c.Hash == s.commitCache.was }); prev >= 0 && prev > at {
		dir = -1
	}
	s.commitCache.was = hash
	for _, j := range aheadIndexes(at, dir, len(s.git.commits)) {
		s.prefetchCommit(s.git.commits[j].Hash)
	}
}

// aheadIndexes are the rows to read from row at when the review moves by dir
// (+1 down the list, -1 up): three in that direction, then one behind.
func aheadIndexes(at, dir, n int) []int {
	var out []int
	for _, j := range []int{at + dir, at + 2*dir, at + 3*dir, at - dir} {
		if j >= 0 && j < n {
			out = append(out, j)
		}
	}
	return out
}

// hoverCommit notes that the pointer is on a commit row: after it has rested
// there for commitHoverDwell the commit is read ahead, so the click that
// usually follows finds it ready. Called every frame the row is hovered.
func (s *Shell) hoverCommit(hash string) {
	if s.commitCache.hover == hash {
		return
	}
	s.commitCache.hover = hash
	time.AfterFunc(commitHoverDwell, func() {
		s.applyOnUI(func() {
			if s.commitCache.hover == hash {
				s.prefetchCommit(hash)
			}
		})
	})
}

// prefetchTip reads the newest commit of a freshly read history, so the first
// look at Commits finds it ready.
func (s *Shell) prefetchTip(commits []gitworkbench.CommitInfo) {
	if len(commits) > 0 {
		s.prefetchCommit(commits[0].Hash)
	}
}
