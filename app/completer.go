package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/chzyer/readline"
)

var completionSpecs = make(map[string]string)

// ShellCompleter 实现了 readline.AutoCompleter 接口
type ShellCompleter struct {
	lastPrefix string // 记住: 上次按 <tab> 时，用户输入了什么
	tabCount   int
	terminal   *readline.Terminal // 用于安全输出 bell 和列表
	readline   *readline.Instance // 用于刷新显示
}

func (c *ShellCompleter) Do(line []rune, pos int) ([][]rune, int) {
	s := string(line[:pos])

	// 判断是否连续按 <tab> ==========================
	// 如果这次输入和上次不一样，说明用户中间打字了，重新计数
	if s != c.lastPrefix {
		c.lastPrefix = s
		c.tabCount = 1
	} else {
		// 输入完全一样，说明用户在连续按 <tab>
		c.tabCount++
	}

	// 1. 收集所有可能的候选词
	var candidates []string

	// 判断是否有空格， 有空格就补文件名， 没有空格就补命令
	if strings.Contains(s, " ") {
		// 提取命令名
		cmdName, _, _ := strings.Cut(s, " ")
		// 检查是否有注册的 completer
		if scriptPath, ok := completionSpecs[cmdName]; ok {
			// 提取当前正在补全的词
			wordBeingCompleted := getLastArg(s)

			// 提取前一个词
			previousWord := ""
			// 去掉当前词， 然后取最后一个词
			trimmed := strings.TrimSuffix(s, wordBeingCompleted)
			trimmed = strings.TrimSpace(trimmed)
			// 再从 trimmed 中取最后一个词
			parts := strings.Fields(trimmed)
			if len(parts) > 0 {
				previousWord = parts[len(parts)-1]
			}

			// 运行脚本， 传递三个参数
			compLine := string(line)
			compPoint := len(s)
			cmd := exec.Command(scriptPath, cmdName, wordBeingCompleted, previousWord)
			cmd.Env = append(os.Environ(), "COMP_LINE="+compLine, fmt.Sprintf("COMP_POINT=%d", compPoint))
			output, err := cmd.Output()
			if err == nil {
				lines := strings.SplitSeq(string(output), "\n")
				for line := range lines {
					line = strings.TrimSpace(line)
					if line != "" {
						candidates = append(candidates, line)
					}
				}
			}
		} else {
			// 没有注册 completer, 回退到文件补全
			prefix := getLastArg(s)
			candidates = findFileCompletions(prefix)
		}
	} else {
		// 内建命令候选
		builtins := []string{"echo", "exit", "type", "pwd", "cd", "complete", "jobs"}
		for _, cmd := range builtins {
			if strings.HasPrefix(cmd, s) {
				candidates = append(candidates, cmd)
			}
		}
		// 外部可执行文件候选
		externalCmds := findPathCompletions(s)
		candidates = append(candidates, externalCmds...)
	}

	// 去重 + 排序
	seen := make(map[string]bool)
	unique := make([]string, 0, len(candidates))
	for _, cand := range candidates {
		if !seen[cand] {
			seen[cand] = true
			unique = append(unique, cand)
		}
	}
	candidates = unique
	slices.Sort(candidates)

	// 处理补全逻辑
	if len(candidates) == 0 {
		if s != "" && c.terminal != nil {
			c.terminal.Bell()
		}
		return nil, 0
	}
	//只剩一个候选，直接补全剩余部分并加空格
	if len(candidates) == 1 {
		var prefix string
		if strings.Contains(s, " ") {
			prefix = getLastArg(s)
		} else {
			prefix = s
		}

		// 判断唯一候选是否是目录
		suffix := " "
		if info, err := os.Stat(candidates[0]); err == nil && info.IsDir() {
			suffix = "/"
		}
		remaining := candidates[0][len(prefix):] + suffix
		return [][]rune{[]rune(remaining)}, pos
	}
	// 多个候选, 寻找公共前缀
	commonPrefix := candidates[0]
	for _, cand := range candidates[1:] {
		minLen := min(len(cand), len(commonPrefix))
		i := 0
		for i < minLen && commonPrefix[i] == cand[i] {
			i++
		}
		commonPrefix = commonPrefix[:i]
	}
	if len(commonPrefix) > 0 && len(commonPrefix) > len(getLastArg(s)) {
		remaining := commonPrefix[len(getLastArg(s)):]
		return [][]rune{[]rune(remaining)}, pos
	}
	// 连续按 <tab> 显示列表
	if c.tabCount == 1 {
		if c.terminal != nil {
			c.terminal.Bell()
		}
		return nil, 0
	}

	// 构建显示列表: 目录加 /. 文件不加
	displayCandidates := make([]string, len(candidates))
	for i, cand := range candidates {
		displayCandidates[i] = cand
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			displayCandidates[i] = cand + "/"
		}
	}

	// Print completion list (使用两个空格分隔)
	if c.terminal != nil {
		c.terminal.Print("\r\n" + strings.Join(displayCandidates, "  ") + "\r\n")
	} else {
		fmt.Println(strings.Join(displayCandidates, "  "))
	}
	// Force readline to refresh the prompt
	if c.readline != nil {
		c.readline.Refresh()
	}
	return nil, 0
}

func findPathCompletions(partial string) []string {
	var matches []string
	if partial == "" {
		return matches
	}
	pathEnv := os.Getenv("PATH")
	if pathEnv == "" {
		return matches
	}
	// use map to remove duplicates
	seen := make(map[string]bool)
	for dir := range strings.SplitSeq(pathEnv, string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, file := range files {
			if file.IsDir() {
				continue
			}

			name := file.Name()
			// for windows
			if strings.HasPrefix(name, partial) {
				fullPath := filepath.Join(dir, name)
				if isExecutable(fullPath) {
					if runtime.GOOS == "windows" {
						lowerName := strings.ToLower(name)
						if strings.HasSuffix(lowerName, ".exe") || strings.HasSuffix(lowerName, ".bat") || strings.HasSuffix(lowerName, ".cmd") {
							name = name[:strings.LastIndex(name, ".")]
						}
					}
				}
				if !seen[name] {
					seen[name] = true
					matches = append(matches, name)
				}
			}
		}
	}
	return matches
}

func getLastArg(line string) string {
	parts := strings.Split(line, " ")
	return parts[len(parts)-1]
}

func findFileCompletions(prefix string) []string {
	var matches []string
	var dir, filePrefix string

	// 路径分割
	lastSlash := strings.LastIndex(prefix, "/")
	if lastSlash == -1 {
		dir = "."
		filePrefix = prefix
	} else {
		dir = prefix[:lastSlash+1] // 包含末尾的 "/"
		filePrefix = prefix[lastSlash+1:]
	}

	// 读取 dir 目录
	files, err := os.ReadDir(dir)
	if err != nil {
		return matches
	}

	// 遍历文件， 匹配 filePrefix
	for _, file := range files {
		name := file.Name()
		if strings.HasPrefix(name, filePrefix) {
			if dir == "." {
				matches = append(matches, name)
			} else {
				// 返回完整路径: 目录 + 文件名
				matches = append(matches, dir+name)
			}
		}
	}
	return matches
}
