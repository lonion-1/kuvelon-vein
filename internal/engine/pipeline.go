package engine

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/lonion-1/kuvelon-vein/internal/dedup"
	"github.com/lonion-1/kuvelon-vein/internal/frontier"
	"github.com/lonion-1/kuvelon-vein/internal/model"
)

type ScopeGuard interface {
	Allow(canonicalURL string) bool
}

type FetchResponse struct {
	FinalURL      string
	StatusCode    int
	ContentType   string
	ContentLength int64
	Body          []byte
}

type Fetcher interface {
	Fetch(ctx context.Context, task model.Task) (FetchResponse, error)
}

type Parser interface {
	Extract(baseURL string, resp FetchResponse) []model.Task
}

type Store interface {
	Write(ctx context.Context, ev model.Event) error
}

type Config struct {
	RunID          string
	Workers        int
	MaxDepth       int
	MaxTasks       int
	DangerousPaths []string
}

type queuedTask struct {
	task model.Task
	eval dedup.Result
}

type Pipeline struct {
	cfg     Config
	scope   ScopeGuard
	trap    *frontier.TrapGuard
	dedup   *dedup.Gate
	fetcher Fetcher
	parser  Parser
	store   Store
	onDrop  func(reason, canonicalURL string)

	mu       sync.Mutex
	cond     *sync.Cond
	queue    []queuedTask
	inFlight int
	enqueued int
	done     bool
}

func NewPipeline(
	cfg Config,
	scope ScopeGuard,
	trap *frontier.TrapGuard,
	gate *dedup.Gate,
	fetcher Fetcher,
	parser Parser,
	store Store,
	onDrop func(reason, canonicalURL string),
) *Pipeline {
	if cfg.Workers <= 0 {
		cfg.Workers = 4
	}
	if cfg.MaxDepth <= 0 {
		cfg.MaxDepth = 3
	}
	normalizedDanger := make([]string, 0, len(cfg.DangerousPaths))
	for _, dp := range cfg.DangerousPaths {
		dp = strings.ToLower(strings.Trim(strings.TrimSpace(dp), "/"))
		if dp != "" {
			normalizedDanger = append(normalizedDanger, dp)
		}
	}
	cfg.DangerousPaths = normalizedDanger

	p := &Pipeline{
		cfg:     cfg,
		scope:   scope,
		trap:    trap,
		dedup:   gate,
		fetcher: fetcher,
		parser:  parser,
		store:   store,
		onDrop:  onDrop,
	}
	p.cond = sync.NewCond(&p.mu)
	return p
}

func (p *Pipeline) Run(ctx context.Context, seeds []model.Task) error {
	for _, s := range seeds {
		p.enqueue(s)
	}

	p.mu.Lock()
	empty := len(p.queue) == 0
	p.mu.Unlock()
	if empty {
		return nil
	}

	stopCtx := make(chan struct{})
	defer close(stopCtx)
	go func() {
		select {
		case <-ctx.Done():
			p.mu.Lock()
			p.done = true
			p.cond.Broadcast()
			p.mu.Unlock()
		case <-stopCtx:
		}
	}()

	var wg sync.WaitGroup
	for i := 0; i < p.cfg.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p.worker(ctx)
		}()
	}
	wg.Wait()
	return ctx.Err()
}

func (p *Pipeline) worker(ctx context.Context) {
	for {
		item, ok := p.pop(ctx)
		if !ok {
			return
		}
		p.process(ctx, item)
		p.finishTask()
	}
}

func (p *Pipeline) process(ctx context.Context, item queuedTask) {
	resp, err := p.fetcher.Fetch(ctx, item.task)
	if err != nil {
		p.reportDrop("fetch_error", item.eval.CanonicalURL)
		return
	}

	ev := model.Event{
		SchemaVersion: model.SchemaVersionV1,
		RunID:         p.cfg.RunID,
		Host:          item.eval.Host,
		Method:        item.task.Method,
		URL:           item.task.URL,
		CanonicalURL:  item.eval.CanonicalURL,
		Pattern:       item.eval.Pattern,
		Signature:     item.eval.Signature,
		ParamKeys:     item.eval.ParamKeys,
		Source:        item.task.Source,
		Kind:          item.task.Kind,
		OriginURL:     item.task.OriginURL,
		StatusCode:    resp.StatusCode,
		ContentType:   resp.ContentType,
		ContentLength: resp.ContentLength,
		Depth:         item.task.Depth,
		DiscoveredAt:  time.Now().UTC(),
	}
	if err := p.store.Write(ctx, ev); err != nil {
		p.reportDrop("store_error", item.eval.CanonicalURL)
	}

	if item.task.Depth >= p.cfg.MaxDepth {
		return
	}
	baseURL := resp.FinalURL
	if baseURL == "" {
		baseURL = item.eval.CanonicalURL
	}
	for _, next := range p.parser.Extract(baseURL, resp) {
		next.Depth = item.task.Depth + 1
		if next.OriginURL == "" {
			next.OriginURL = baseURL
		}
		p.enqueue(next)
	}
}

// enqueue adalah satu pintu wajib: canonical -> scope -> danger -> trap -> dedup -> queue.
func (p *Pipeline) enqueue(task model.Task) {
	if task.Method == "" {
		task.Method = "GET"
	}
	canon, err := p.dedup.Canonicalize(task.URL)
	if err != nil {
		p.reportDrop("invalid_url", task.URL)
		return
	}
	if !p.scope.Allow(canon) {
		p.reportDrop("out_of_scope", canon)
		return
	}
	if p.isDangerous(canon) {
		p.reportDrop("dangerous_path", canon)
		return
	}
	if err := p.trap.Check(canon); err != nil {
		p.reportDrop(err.Error(), canon)
		return
	}

	res := p.dedup.EvaluateCanonical(task.Method, canon)
	if res.Decision != dedup.DecisionAllow {
		p.reportDrop(string(res.Decision), canon)
		return
	}

	p.mu.Lock()
	if p.done || (p.cfg.MaxTasks > 0 && p.enqueued >= p.cfg.MaxTasks) {
		p.mu.Unlock()
		return
	}
	task.URL = canon
	p.queue = append(p.queue, queuedTask{task: task, eval: res})
	p.enqueued++
	p.cond.Signal()
	p.mu.Unlock()
}

func (p *Pipeline) pop(ctx context.Context) (queuedTask, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.queue) == 0 && p.inFlight > 0 && !p.done && ctx.Err() == nil {
		p.cond.Wait()
	}
	if ctx.Err() != nil || p.done || len(p.queue) == 0 {
		return queuedTask{}, false
	}
	item := p.queue[0]
	p.queue[0] = queuedTask{}
	p.queue = p.queue[1:]
	p.inFlight++
	return item, true
}

func (p *Pipeline) finishTask() {
	p.mu.Lock()
	p.inFlight--
	if len(p.queue) == 0 && p.inFlight == 0 {
		p.cond.Broadcast()
	}
	p.mu.Unlock()
}

func (p *Pipeline) isDangerous(canonicalURL string) bool {
	if len(p.cfg.DangerousPaths) == 0 {
		return false
	}
	lower := strings.ToLower(canonicalURL)
	for _, dp := range p.cfg.DangerousPaths {
		// Cocokkan segmen path secara eksak agar /docs/logout-flow tidak ikut terbuang.
		if strings.Contains(lower, "/"+dp+"/") || strings.HasSuffix(lower, "/"+dp) || strings.Contains(lower, "/"+dp+"?") {
			return true
		}
	}
	return false
}

func (p *Pipeline) reportDrop(reason, u string) {
	if p.onDrop != nil {
		p.onDrop(reason, u)
	}
}
