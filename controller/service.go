package controller

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"sync"
	"time"
	"webapp/config"

	"github.com/gin-gonic/gin"
	"github.com/shirou/gopsutil/cpu"
	"github.com/shirou/gopsutil/host"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/mem"
)

func Http(c *gin.Context) {
	// 获取请求上下文
	ctx := c.Request.Context()
	// 获取请求参数
	params, _ := c.Get("params")
	// 格式请求参数
	p := params.(map[string]any)
	// 返回值
	var err error
	var data = p

	select {
	case <-ctx.Done():
		c.Set("res", map[string]any{"err": errors.New("请求被取消或超时"), "data": data})
	default:
		c.Set("res", map[string]any{"err": err, "data": data})
	}
}

// SystemInfoCache 缓存系统信息
type SystemInfoCache struct {
	sync.RWMutex
	Data      map[string]any
	Timestamp time.Time
}

var (
	infoCache  SystemInfoCache
	cacheMutex sync.RWMutex
	cacheTTL   = 5 * time.Second // 缓存有效期
)

var (
	lastShutdownCache time.Time
	shutdownCacheOnce sync.Once
)

// GetSystemInfo 获取系统信息（并发安全，带缓存）
func GetSystemInfo(c *gin.Context) {
	// 检查缓存是否有效
	if cached := getCachedInfo(); cached != nil {
		c.Set("res", map[string]any{"err": nil, "data": cached})
		return
	}

	// 使用 channel 收集结果
	type result struct {
		key   string
		value any
		err   error
	}
	// 缓冲区大小为4，对应4个goroutine
	resultChan := make(chan result, 4)

	// 并发获取各类信息
	go func() {
		info, err := getHostInfo()
		resultChan <- result{"host", info, err}
	}()

	go func() {
		info, err := getCPUInfo()
		resultChan <- result{"cpu", info, err}
	}()

	go func() {
		info, err := getMemoryInfo()
		resultChan <- result{"memory", info, err}
	}()

	go func() {
		info, err := getDiskInfo()
		resultChan <- result{"disk", info, err}
	}()

	// 收集结果
	data := make(map[string]any)
	var errs []error

	// 使用 context 设置超时
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	for i := 0; i < 4; i++ {
		select {
		case res := <-resultChan:
			if res.err != nil {
				errs = append(errs, res.err)
			} else {
				data[res.key] = res.value
			}
		case <-ctx.Done():
			errs = append(errs, fmt.Errorf("获取系统信息超时"))
			break
		}
	}

	// 处理错误
	if len(errs) > 0 {
		c.Set("res", map[string]any{"err": errs, "data": data})
		return
	}

	// 更新缓存
	updateCache(data)

	// 返回结果
	c.Set("res", map[string]any{"err": nil, "data": data})
}

// getCachedInfo 获取缓存的系统信息
func getCachedInfo() map[string]any {
	cacheMutex.RLock()
	defer cacheMutex.RUnlock()

	if time.Since(infoCache.Timestamp) < cacheTTL {
		// 返回缓存的深拷贝以避免外部修改
		copied := make(map[string]any)
		jsonData, _ := config.JSON.Marshal(infoCache.Data)
		_ = config.JSON.Unmarshal(jsonData, &copied)
		return copied
	}
	return nil
}

// updateCache 更新缓存(优化为更高效的深拷贝方式)
func updateCache(data map[string]any) {
	cacheMutex.Lock()
	defer cacheMutex.Unlock()

	copied := make(map[string]any, len(data))
	for k, v := range data {
		copied[k] = v
	}

	infoCache.Data = copied
	infoCache.Timestamp = time.Now()
}

func estimateLastShutdown(bootTime uint64, uptime uint64) (time.Time, error) {
	shutdownCacheOnce.Do(func() {
		if uptime == 0 {
			return
		}
		shutdownTime := time.Unix(int64(bootTime), 0).Add(-time.Duration(uptime) * time.Second)
		if !shutdownTime.Before(time.Unix(0, 0)) {
			lastShutdownCache = shutdownTime
		}
	})

	if lastShutdownCache.IsZero() {
		return time.Time{}, fmt.Errorf("无法确定关机时间")
	}
	return lastShutdownCache, nil
}

// getHostInfo 获取主机信息（兼容性改进版）
func getHostInfo() (map[string]any, error) {
	info, err := host.Info()
	if err != nil {
		// 尝试提供最基本的信息，即使部分API失败
		hostname, _ := os.Hostname()
		return map[string]any{
			"hostname": hostname,
			"os":       runtime.GOOS,
			"error":    err.Error(),
		}, nil // 注意：这里返回nil错误，但包含错误信息
	}

	result := map[string]any{
		"hostname": info.Hostname,
		"os":       info.OS,
	}

	// 获取当前系统时间
	currentTime := time.Now()
	result["currentTime"] = currentTime.Unix()

	// 可选字段，只有在有值时添加
	if info.Uptime > 0 {
		result["uptime"] = info.Uptime
		result["boot_time"] = info.BootTime
		// 计算并添加关机时间估计
		if shutdownTime, err := estimateLastShutdown(info.BootTime, info.Uptime); err == nil {
			result["last_shutdown_time"] = shutdownTime.Unix()
		}
	}

	if info.Platform != "" {
		result["platform"] = info.Platform
	}

	if info.PlatformFamily != "" {
		result["platform_family"] = info.PlatformFamily
	}

	if info.PlatformVersion != "" {
		result["platform_version"] = info.PlatformVersion
	}

	if info.KernelVersion != "" {
		result["kernel_version"] = info.KernelVersion
	}

	return result, nil
}

// getCPUInfo 获取CPU信息（兼容性改进版）
func getCPUInfo() (map[string]interface{}, error) {
	infos, err := cpu.Info()
	if err != nil {
		return nil, fmt.Errorf("获取CPU信息失败: %v", err)
	}

	if len(infos) == 0 {
		return nil, errors.New("未检测到CPU信息")
	}

	// 获取CPU使用率（忽略首次调用）
	_, _ = cpu.Percent(100*time.Millisecond, false)         // 预热
	percent, err := cpu.Percent(300*time.Millisecond, true) // 缩短等待时间，获取所有CPU
	if err != nil {
		return nil, fmt.Errorf("获取CPU使用率失败: %v", err)
	}

	// 计算平均使用率
	var avgPercent float64
	if len(percent) > 0 {
		sum := 0.0
		for _, p := range percent {
			sum += p
		}
		avgPercent = sum / float64(len(percent))
	}

	// 收集所有CPU的共性信息
	result := map[string]interface{}{
		"model_name":     infos[0].ModelName, // 假设所有CPU型号相同
		"physical_cores": runtime.NumCPU(),   // 物理核心数
		"logical_cores":  len(percent),       // 逻辑核心数
		"usage_percent":  avgPercent,
	}

	// 特殊处理：只有x86架构通常有明确的MHz信息
	if infos[0].Mhz > 0 {
		result["mhz"] = infos[0].Mhz
	}

	// 如果是多CPU插槽系统，添加额外信息
	if len(infos) > 1 {
		var models []string
		for _, info := range infos {
			models = append(models, info.ModelName)
		}
		result["sockets"] = len(infos)
		result["all_models"] = models
	}

	return result, nil
}

// getMemoryInfo 获取内存信息（精简版）
func getMemoryInfo() (map[string]any, error) {
	vm, err := mem.VirtualMemory()
	if err != nil {
		// 返回部分错误信息而非完全失败
		return map[string]any{
			"error": err.Error(),
		}, nil
	}

	result := map[string]any{
		"total":        vm.Total,
		"available":    vm.Available,
		"used":         vm.Used,
		"used_percent": math.Round(vm.UsedPercent*100) / 100, // 保留两位小数
		"free":         vm.Free,
	}

	return result, nil
}

// getDiskInfo 获取磁盘信息（新增函数）
func getDiskInfo() (map[string]any, error) {
	partitions, err := disk.Partitions(false)
	if err != nil {
		// 返回部分错误信息而非完全失败
		return map[string]any{
			"error": err.Error(),
		}, nil
	}

	var total uint64 = 0
	var used uint64 = 0
	var free uint64 = 0

	// 计算所有分区的总和
	for _, partition := range partitions {
		usage, err := disk.Usage(partition.Mountpoint)
		if err != nil {
			continue // 跳过无法读取的分区
		}
		total += usage.Total
		used += usage.Used
		free += usage.Free
	}

	// 计算使用率
	usedPercent := 0.0
	if total > 0 {
		usedPercent = float64(used) / float64(total) * 100
	}

	return map[string]any{
		"total":        total,
		"used":         used,
		"free":         free,
		"used_percent": math.Round(usedPercent*100) / 100, // 保留两位小数,
	}, nil
}
