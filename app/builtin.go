package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var historyList []string
var historyOffset int // 记录上次写入/读取文件时的长度

func addHistory(command string) {
	if command != "" {
		historyList = append(historyList, command)
	}
}

func builtinHistory(args []string, w io.Writer, stderr io.Writer) {
	// handle history -r <file>
	if len(args) > 2 && args[1] == "-r" {
		filePath := args[2]
		data, err := os.ReadFile(filePath)
		if err != nil {
			fmt.Fprintf(stderr, "history: %v\n", err)
			return
		}
		lines := strings.SplitSeq(string(data), "\n")
		for line := range lines {
			line = strings.TrimSpace(line)
			if line != "" {
				historyList = append(historyList, line)
			}
		}
		historyOffset = len(historyList) // 读取的文件内容视为已同步
		return
	}

	// handle history -w <file>
	if len(args) > 2 && args[1] == "-w" {
		filePath := args[2]
		content := strings.Join(historyList, "\n")
		if len(historyList) > 0 {
			content += "\n"
		}
		err := os.WriteFile(filePath, []byte(content), 0644) // 普通文件0644; 脚本文件0755
		// | 位   | 八进制值 | 二进制   | 含义                            |
		// | --- | ---- | ----- | ----------------------------- |
		// | `0` | —    | —     | 前缀，表示这是八进制数                   |
		// | `6` | 4+2  | `110` | **所有者**（owner）：可读 + 可写（`rw-`） |
		// | `4` | 4    | `100` | **组**（group）：只读（`r--`）        |
		// | `4` | 4    | `100` | **其他人**（others）：只读（`r--`）     |
		if err != nil {
			fmt.Fprintf(stderr, "history: %v\n", err)
		}
		historyOffset = len(historyList) // 全部已同步
		return
	}

	// handle history -a <path_to_history_file>
	if len(args) > 2 && args[1] == "-a" {
		filePath := args[2]
		newCommand := historyList[historyOffset:] //只取上次同步后新增的
		if len(newCommand) > 0 {
			content := strings.Join(newCommand, "\n") + "\n"
			f, err := os.OpenFile(filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
			if err != nil {
				fmt.Fprintf(stderr, "history: %v\n", err)
				return
			}
			defer f.Close()
			_, err = f.WriteString(content)
			if err != nil {
				fmt.Fprintf(stderr, "history: %v\n", err)
				return
			}
		}
		historyOffset = len(historyList) // 更新同步位置
		return
	}

	// handle history <n> or history
	count := len(historyList)

	// 如果有参数，解析为显示条数
	if len(args) > 1 {
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 0 {
			fmt.Fprintln(w, "history: invalid argument")
			return
		}
		count = n
	}

	// 计算起始索引: 显示最后 count 条
	start := 0
	if count < len(historyList) {
		start = len(historyList) - count
	}
	// 编号从 1 开始，保持连续
	for i := start; i < len(historyList); i++ {
		fmt.Fprintf(w, "%5d %s\n", i+1, historyList[i])
	}
}

func loadHistoryFromFile(filePath string) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return // 文件不存在不报错
	}
	lines := strings.SplitSeq(string(data), "\n")
	for line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			historyList = append(historyList, line)
		}
	}
	historyOffset = len(historyList)
}

func saveHistoryToFile(filePath string) {
	content := strings.Join(historyList, "\n")
	if len(historyList) > 0 {
		content += "\n"
	}
	_ = os.WriteFile(filePath, []byte(content), 0644)
}

func builtinEcho(args []string, w io.Writer) {
	fmt.Fprintln(w, strings.Join(args[1:], " "))
}

func builtinPwd(w io.Writer) {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Println("pwd: error")
		return
	}
	fmt.Fprintln(w, cwd)
}

func builtinCd(args []string, stderr io.Writer) {
	if len(args) < 2 {
		fmt.Fprintln(stderr, "cd: expected one argument")
		return
	}
	dir := args[1]
	if strings.HasPrefix(dir, "~") {
		home := os.Getenv("HOME")
		if home == "" {
			fmt.Fprintln(stderr, "cd: HOME not set")
			return
		}
		if dir == "~" {
			dir = home
		} else {
			dir = filepath.Join(home, dir[1:])
		}
	}
	if err := os.Chdir(dir); err != nil {
		if os.IsNotExist(err) {
			fmt.Fprintf(stderr, "cd: %s: No such file or directory\n", dir)
		} else {
			fmt.Fprintf(stderr, "cd: %s: %v\n", dir, err)
		}
	}
}

func builtinType(target string, builtins map[string]bool, w io.Writer, stderr io.Writer) {
	// 1. whether or not builtin
	if builtins[target] {
		fmt.Fprintf(w, "%s is a shell builtin\n", target)
		return
	}

	if fullPath := findExecutable(target); fullPath != "" {
		fmt.Fprintf(w, "%s is %s\n", target, fullPath)
	} else {
		fmt.Fprintf(stderr, "%s: not found\n", target)
	}
}

func builtinComplete(args []string, w io.Writer, stderr io.Writer) {
	// args[0] = "complete"
	// 检查参数量
	if len(args) < 2 {
		fmt.Fprintln(stderr, "complete: missing argument")
		return
	}

	flag := args[1]
	switch flag {
	case "-C":
		// 注册补全脚本
		// 格式: complete -C <script_path> <command>
		if len(args) < 4 {
			fmt.Fprintln(stderr, "complete: missing argument")
			return
		}
		scriptPath := args[2]
		commandName := args[3]
		completionSpecs[commandName] = scriptPath
	// 注册成功, 无输出
	case "-p":
		if len(args) < 3 {
			fmt.Fprintln(stderr, "complete: missing argument after -p")
			return
		}
		// 获取命令名
		commandName := args[2]
		if scriptPath, ok := completionSpecs[commandName]; ok {
			fmt.Fprintf(w, "complete -C '%s' %s\n", scriptPath, commandName)
		} else {
			fmt.Fprintf(stderr, "complete: %s: no completion specification\n", commandName)
		}
	case "-r":
		// 移除补全规则
		// 格式: complete -r <command>
		if len(args) < 3 {
			fmt.Fprintln(stderr, "complete: missing argument")
			return
		}
		commandName := args[2]
		delete(completionSpecs, commandName)
	default:
		// others flags
		fmt.Fprintf(stderr, "complete: usage: complete -p <command>\n")
	}
}

var shellVars = make(map[string]string)

func builtinDeclare(args []string, w io.Writer, stderr io.Writer) {
	// condition 1: declare -p NAME

	if len(args) >= 3 && args[1] == "-p" {
		name := args[2]
		if !inValidIdentifier(name) {
			fmt.Fprintf(stderr, "declare: `%s': not a valid identifier\n", name)
			return
		}
		if val, exists := shellVars[name]; exists {
			fmt.Fprintf(w, "declare -- %s=\"%s\"\n", name, val)

		} else {
			fmt.Fprintf(stderr, "declare: %s: not found\n", name)
		}
		return
	}

	// condition 2: declare NAME=VALUE
	if len(args) >= 2 {
		assignment := args[1]
		name, val, found := strings.Cut(assignment, "=")
		if found {
			if !inValidIdentifier(name) {
				fmt.Fprintf(stderr, "declare: `%s=%s': not a valid identifier\n", name, val)
			}
			shellVars[name] = val
			return // 存储成功 无输出
		}
	}

	// 参数不够或格式不对
	fmt.Fprintln(stderr, "declare: usage: declare NAME=VALUE or declare -p NAME")
}

func inValidIdentifier(name string) bool {
	if len(name) == 0 {
		return false
	}
	// 首字符: 字母或下划线
	if !isVarNameStart(name[0]) {
		return false
	}
	// 其余: 字母、数字、下划线
	for i := 1; i < len(name); i++ {
		if !isVarNameChar(name[i]) {
			return false
		}
	}
	return true
}

func expandVariables(args []string) []string {
	var result []string
	for _, arg := range args {
		expanded := expandSingleArg(arg)
		if expanded != "" {
			result = append(result, expandSingleArg(arg))
		}
	}
	return result
}

func expandSingleArg(arg string) string {
	var result strings.Builder
	i := 0
	for i < len(arg) {
		// 找到下一个 $
		dollarIdx := strings.IndexByte(arg[i:], '$')
		if dollarIdx == -1 {
			// 没有 $ 了，剩余部分直接写入
			result.WriteString(arg[i:])
			break
		}
		dollarIdx += i // 转成绝对索引

		// 把 $ 之前的部分写入
		result.WriteString(arg[i:dollarIdx])

		// 从 $ 后面开始解析变量名
		// 判断是 ${VAR} 还是 $VAR
		j := dollarIdx + 1
		if j < len(arg) && arg[j] == '{' {
			// ${VAR} 形式
			closeIdx := strings.IndexByte(arg[j+1:], '}')
			if closeIdx == -1 {
				// 没有匹配的 } 保持原样
				result.WriteByte('$')
				i = dollarIdx + 1
				continue
			}
			closeIdx += j + 1 // 转换为绝对索引
			name := arg[j+1 : closeIdx]
			if val, exists := shellVars[name]; exists {
				result.WriteString(val)
			}
			i = closeIdx + 1
		} else if j < len(arg) && isVarNameStart(arg[j]) {
			// $VAR 形式
			j++ // 首字符已确认合法
			for j < len(arg) && isVarNameChar(arg[j]) {
				j++ // 继续后续字符
			}
			name := arg[dollarIdx+1 : j]
			if val, exists := shellVars[name]; exists {
				result.WriteString(val)
			}
			// 变量不存在 → 替换成空字符串（不写）
			i = j
		} else {
			// $ 后面既不是合法变量开头也不是 {，保留这个 $
			result.WriteByte('$')
			i = dollarIdx + 1
		}
	}
	return result.String()
}

func isVarNameStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isVarNameChar(ch byte) bool {
	return isVarNameStart(ch) || (ch >= '0' && ch <= '9')
}
