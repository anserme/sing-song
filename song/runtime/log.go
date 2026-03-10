package runtime

import "github.com/sagernet/sing-box/option"

// BuildDefaultLog 生成固定的日志配置：
func BuildDefaultLog(level string) *option.LogOptions {
	return &option.LogOptions{
		Disabled: false,
		Level:    level,
		//Output:    "song.log",
		Timestamp: true,
	}
}
