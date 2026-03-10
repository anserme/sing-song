package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	runtimeDebug "runtime/debug"
	"syscall"
	"time"

	songrt "github.com/sagernet/sing-box/song/runtime"

	"github.com/sagernet/sing-box"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/spf13/cobra"
)

var (
	cfgPath           string
	disableColor      bool
	workingDir        string
	configPaths       []string
	configDirectories []string
	globalCtx         = context.Background()
)

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:              "sing-song",
		Short:            "sing-song: 面板驱动的 sing-box 运行器",
		PersistentPreRun: preRun,
	}
	root.AddCommand(newSongCmd())
	return root
}

func newSongCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "song",
		Short: "运行由面板编排的 sing-box",
		RunE: func(cmd *cobra.Command, args []string) error {
			return run()
		},
	}
	cmd.Flags().StringVarP(&cfgPath, "config", "c", "config.json", "面板配置文件路径")
	cmd.Flags().BoolVar(&disableColor, "disable-color", false, "禁用彩色日志")
	return cmd
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// -------------------- 主流程 --------------------

func run() error {
	osSignals := make(chan os.Signal, 1)
	signal.Notify(osSignals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(osSignals)

	for {
		instance, cancel, err := create()
		if err != nil {
			return err
		}
		runtimeDebug.FreeOSMemory()

		for {
			osSignal := <-osSignals
			if osSignal == syscall.SIGHUP {
				err = check()
				if err != nil {
					log.Error(E.Cause(err, "重载服务"))
					continue
				}
			}
			// 进入关闭流程
			cancel()
			closeCtx, closed := context.WithCancel(context.Background())
			go closeMonitor(closeCtx)
			err = instance.Close()
			closed()
			if osSignal != syscall.SIGHUP {
				if err != nil {
					log.Error(E.Cause(err, "sing-box 未正常关闭"))
				}
				return nil
			}
			break
		}
	}
}

func closeMonitor(ctx context.Context) {
	time.Sleep(C.FatalStopTimeout)
	select {
	case <-ctx.Done():
		return
	default:
	}
	log.Fatal("sing-box 未能关闭！")
}

// -------------------- 创建实例 --------------------

// create 从面板获取配置并创建 sing-box 实例
func create() (*box.Box, context.CancelFunc, error) {
	// 1. 创建面板客户端
	panelClient, err := songrt.NewPanelClient(cfgPath)
	if err != nil {
		return nil, nil, E.Cause(err, "创建面板客户端")
	}

	// 2. 从面板获取数据
	ctx, cancel := context.WithCancel(globalCtx)
	if err := panelClient.FetchPanelData(); err != nil {
		cancel()
		return nil, nil, E.Cause(err, "获取面板数据")
	}

	// 3. 生成 sing-box 配置
	opts, err := panelClient.BootstrapOptions(ctx)
	if err != nil {
		cancel()
		return nil, nil, E.Cause(err, "从面板生成配置")
	}

	// 4. 创建 sing-box 实例
	instance, err := box.New(box.Options{
		Context: ctx,
		Options: opts,
	})
	if err != nil {
		cancel()
		return nil, nil, E.Cause(err, "创建服务")
	}

	// 5. 启动保护：Start 期间如果收到信号则取消并触发强关
	osSignals := make(chan os.Signal, 1)
	signal.Notify(osSignals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer func() {
		signal.Stop(osSignals)
		close(osSignals)
	}()
	startCtx, finishStart := context.WithCancel(context.Background())
	go func() {
		_, loaded := <-osSignals
		if loaded {
			cancel()
			closeMonitor(startCtx)
		}
	}()

	// 6. 启动实例
	if err = instance.Start(); err != nil {
		finishStart()
		cancel()
		return nil, nil, E.Cause(err, "启动服务")
	}
	finishStart()

	// 4. 更新用户限速
	if err = panelClient.UpdateUserLimits(instance); err != nil {
		log.Error("用户限速更新失败")
	}

	// 7. 启动定时同步任务
	go startSyncLoop(ctx, panelClient, instance)

	return instance, cancel, nil
}

// -------------------- 定时同步任务 --------------------

// startSyncLoop 定时同步面板数据、更新配置、上报流量
func startSyncLoop(ctx context.Context, client *songrt.PanelClient, instance *box.Box) {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	log.Info("同步循环已启动，间隔: 60秒")

	for {
		select {
		case <-ctx.Done():
			log.Info("同步循环已停止")
			return

		case <-ticker.C:
			if err := syncOnce(ctx, client, instance); err != nil {
				log.Error(E.Cause(err, "同步失败"))
			}
		}
	}
}

// syncOnce 执行一次完整的同步流程
func syncOnce(ctx context.Context, client *songrt.PanelClient, instance *box.Box) error {
	// 1. 上报用户流量
	if err := client.ReportUserTraffic(instance); err != nil {
		return fmt.Errorf("上报用户流量: %w", err)
	}
	//log.Debug("用户流量已上报")

	// 2. 上报在线用户IP
	if err := client.ReportNodeOnlineUsers(instance); err != nil {
		return fmt.Errorf("上报在线用户: %w", err)
	}
	//log.Debug("在线用户已上报")

	// 3. 上报审计记录
	if err := client.ReportIllegalUsers(instance); err != nil {
		return fmt.Errorf("上报审计记录: %w", err)
	}
	//log.Debug("审计记录已上报")

	// 4. 获取最新面板数据
	if err := client.FetchPanelData(); err != nil {
		return fmt.Errorf("获取面板数据: %w", err)
	}
	//log.Debug("面板数据已获取")

	// 5. 动态更新配置
	if err := client.RuntimeUpdate(ctx, instance); err != nil {
		return fmt.Errorf("运行时更新: %w", err)
	}
	//log.Debug("运行时配置已更新")

	// 6. 更新用户限速
	if err := client.UpdateUserLimits(instance); err != nil {
		return fmt.Errorf("更新用户限速: %w", err)
	}
	//log.Debug("用户限速已更新")

	return nil
}

// -------------------- 配置检查 --------------------

// check 重启前预校验（例如确认面板可用、配置准备就绪）
// 返回 nil 则进入重启流程；返回错误则放弃本轮重启
func check() error {
	// 可以在这里添加配置验证逻辑
	return nil
}
