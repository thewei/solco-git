package nativeui

/**
 * [INPUT]: commit_review_cache.go、quick_search_test.go 的 quickGraphShell、真实临时仓库
 * [OUTPUT]: 提交预读的合同：沿行进方向读三条、身后读一条、不越界；用户点到正在预读的提交时不再起第二次读，落地时显示；缓存按字节封顶且总留下最新的一条；最新提交在历史读入后就被预读
 * [POS]: 2026-12-09 "提交秒开"的客户端防线（gitkit 一侧是 commit_review_test.go）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"slices"
	"strings"
	"testing"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

func TestAheadIndexesFollowTheDirectionOfTravel(t *testing.T) {
	for _, c := range []struct {
		at, dir, n int
		want       []int
	}{
		{5, 1, 20, []int{6, 7, 8, 4}},
		{5, -1, 20, []int{4, 3, 2, 6}},
		{0, 1, 20, []int{1, 2, 3}},
		{0, -1, 20, []int{1}},
		{19, 1, 20, []int{18}},
		{18, 1, 20, []int{19, 17}},
	} {
		if got := aheadIndexes(c.at, c.dir, c.n); !slices.Equal(got, c.want) {
			t.Errorf("at %d dir %d of %d: %v, want %v", c.at, c.dir, c.n, got, c.want)
		}
	}
}

// A click on a commit that is being read ahead waits for that read: no second
// read starts, and the commit shows when the first lands.
func TestClickingACommitBeingReadAheadWaitsForIt(t *testing.T) {
	_, pump, sh, tt, _ := quickGraphShell(t)
	sh.showView(viewCommits)
	settle(tt, pump, 3)
	hash := sh.git.commits[1].Hash
	key := commitCacheKey(sh.git.root, hash)
	pump.until(t, "reads ahead settle", func() bool { settle(tt, pump, 1); return len(sh.commitCache.inflight) == 0 })
	delete(sh.commitCache.parts, key)   // not remembered yet…
	sh.commitCache.inflight[key] = true // …the read ahead is still running
	log := gitworkbench.NewCommandLog()
	sh.git.runner.Commands = log
	sh.reviewCommit(hash)
	settle(tt, pump, 4)
	if sh.git.commitHash != hash || sh.git.commitSnap != nil {
		t.Fatalf("the review waits: hash=%q snap=%v", sh.git.commitHash, sh.git.commitSnap != nil)
	}
	// Other reads may run meanwhile (the review's neighbours, the file tree of
	// the working copy, a file's text at this commit for the open pane); only
	// one that reads the commit itself would be a second read.
	for _, e := range log.Entries(sh.git.root, true) {
		if slices.ContainsFunc(e.Args, func(a string) bool { return strings.Contains(a, hash) && !strings.HasPrefix(a, hash+":") }) {
			t.Fatalf("a second read was started for a commit already being read: %v", e.Args)
		}
	}
	p := plainCommitReader(sh.git.runner)(sh.git.root, hash)
	if p.err != nil || p.snap == nil {
		t.Fatalf("read: %+v", p)
	}
	sh.commitLanded(sh.git.root, hash, p)
	if sh.git.commitSnap == nil || len(sh.git.gdFiles) == 0 {
		t.Error("the commit shows when the read lands")
	}
	if _, ok := sh.commitCache.get(sh.git.root, hash); !ok || sh.commitCache.inflight[key] {
		t.Error("it is remembered and no longer in flight")
	}
	// A read that lands for a commit nobody is waiting for is only remembered.
	other := sh.git.commits[2].Hash
	sh.commitCache.inflight[commitCacheKey(sh.git.root, other)] = true
	sh.commitLanded(sh.git.root, other, plainCommitReader(sh.git.runner)(sh.git.root, other))
	if sh.git.commitHash != hash {
		t.Errorf("an unwanted landing moved the review to %q", sh.git.commitHash)
	}
}

func TestCommitCacheIsBoundedInBytesAndKeepsTheNewest(t *testing.T) {
	var cc commitReadCache
	big := commitParts{body: string(make([]byte, commitCacheBytes/3))}
	for i := range 6 {
		cc.put("/r", "h"+itoa(i), big)
	}
	if cc.size > commitCacheBytes {
		t.Errorf("%d bytes held, the cap is %d", cc.size, commitCacheBytes)
	}
	if _, ok := cc.get("/r", "h5"); !ok {
		t.Error("the newest is kept")
	}
	if _, ok := cc.get("/r", "h0"); ok {
		t.Error("the oldest went first")
	}
	// One commit larger than the whole cap is still kept (it is the one on screen).
	var one commitReadCache
	one.put("/r", "huge", commitParts{body: string(make([]byte, commitCacheBytes*2))})
	if _, ok := one.get("/r", "huge"); !ok {
		t.Error("a single large commit is kept")
	}
}

func TestTheNewestCommitIsReadAheadWhenTheHistoryArrives(t *testing.T) {
	_, pump, sh, tt, _ := quickGraphShell(t)
	pump.until(t, "the tip is read ahead", func() bool {
		settle(tt, pump, 1)
		_, ok := sh.commitCache.get(sh.git.root, sh.git.commits[0].Hash)
		return ok
	})
}
