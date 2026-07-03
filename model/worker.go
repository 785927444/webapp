package model

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type WorkerPool struct {
	taskQueue   chan func()
	sem         chan struct{}
	closed      uint32
	wg          sync.WaitGroup
	activeCount int32
	maxWorkers  int
}

func NewWorkerPool(maxWorkers, queueSize int) *WorkerPool {

	pool := &WorkerPool{
		taskQueue:  make(chan func(), queueSize),
		sem:        make(chan struct{}, maxWorkers),
		maxWorkers: maxWorkers,
	}

	for i := 0; i < maxWorkers; i++ {
		pool.wg.Add(1)
		go pool.worker()
	}

	return pool
}

func (p *WorkerPool) worker() {
	defer p.wg.Done()

	for task := range p.taskQueue {
		atomic.AddInt32(&p.activeCount, 1)
		task()
		atomic.AddInt32(&p.activeCount, -1)
		<-p.sem
	}
}

func (p *WorkerPool) Submit(task func()) bool {
	if atomic.LoadUint32(&p.closed) == 1 || task == nil {
		return false
	}

	select {
	case p.sem <- struct{}{}: // 1. 获取信号量
		select {
		case p.taskQueue <- task: // 2. 尝试入队
			return true
		default:
			<-p.sem // 3. 队列满时回滚信号量
			return false
		}
	default:
		return false // 4. 信号量不足
	}
}

func (p *WorkerPool) Close() {
	if atomic.CompareAndSwapUint32(&p.closed, 0, 1) {
		close(p.taskQueue)
		p.wg.Wait()
	}
}

// 返回队列总数、剩余队列数、最大工作携程数和使用中工作携程数
func (p *WorkerPool) WorkStatus() {
	fmt.Printf("队列空位：%d \n工作空位：%d \n活跃工作：%d \n\n", cap(p.taskQueue)-len(p.taskQueue), p.maxWorkers-int(atomic.LoadInt32(&p.activeCount)), atomic.LoadInt32(&p.activeCount))
}
