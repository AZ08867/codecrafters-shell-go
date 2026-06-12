package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/chzyer/readline"
)

type Job struct {
	Number  int    // 任务编号 [1], [2] ...
	PID     int    // 进程 ID
	Command string //命令字符串
	Process *os.Process
	Status  string
}

var jobs = make(map[int]*Job) // 全局job列表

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

func main() {
	builtins := map[string]bool{
		"echo":     true,
		"exit":     true,
		"type":     true,
		"pwd":      true,
		"cd":       true,
		"complete": true,
		"jobs":     true,
	}
	completer := &ShellCompleter{}

	rl, err := readline.NewEx(&readline.Config{
		Prompt:       "$ ",
		AutoComplete: completer,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化readline失败: %v\n", err)
		os.Exit(1)
	}
	defer rl.Close()
	completer.terminal = rl.Terminal
	completer.readline = rl
	for {
		reapDoneJobs(os.Stdout)
		line, err := rl.Readline()
		if err != nil {
			if err == io.EOF {
				break
			}
			if err == readline.ErrInterrupt {
				continue
			}
			fmt.Fprintf(os.Stderr, "读取输入错误: %v\n", err)
			continue
		}

		command := strings.TrimSpace(line)
		if command == "" {
			continue
		}
		args := parseArgs(command)

		// 检查是否是后台任务
		// 检查最后一个token是否是&
		isBackground := false
		if len(args) > 0 && args[len(args)-1] == "&" {
			isBackground = true
			args = args[:len(args)-1] // remove &
		}

		// 1. 拆分重定向
		cmdArgs, redirectFile, hasRedirect, isStderr, isAppend := parseRedirect(args)
		if len(cmdArgs) == 0 {
			continue
		}
		cmd := cmdArgs[0]
		// 2. 如果有重定向，打开文件
		var outFile *os.File
		out := os.Stdout
		var errFile *os.File
		errOut := os.Stderr
		if hasRedirect {
			// open file
			if isStderr {
				if isAppend {
					errFile, err = os.OpenFile(redirectFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
				} else {
					errFile, err = os.Create(redirectFile)
				}
				if err != nil {
					fmt.Printf("%s: %v\n", redirectFile, err)
					continue
				}
				errOut = errFile
				defer errFile.Close()
			} else {
				if isAppend {
					outFile, err = os.OpenFile(redirectFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
				} else {
					outFile, err = os.Create(redirectFile)
				}
				if err != nil {
					fmt.Printf("%s: %v\n", redirectFile, err)
					continue
				}
				out = outFile
				// defer close
				defer outFile.Close()
			}
		}
		// 3. 执行命令， 把输出给outfile
		switch cmd {
		case "exit":
			return
		case "echo":
			builtinEcho(cmdArgs, out)
		case "pwd":
			builtinPwd(out)
		case "cd":
			builtinCd(cmdArgs, errOut)
		case "type":
			if len(cmdArgs) < 2 {
				fmt.Fprintln(errOut, "type: missing argument")
			} else {
				builtinType(cmdArgs[1], builtins, out, errOut)
			}
		case "complete":
			builtinComplete(cmdArgs, out, errOut)
		case "jobs":
			builtinJobs(out)
		default:
			executeExternalCommand(cmdArgs, builtins, out, errOut, isBackground)
		}
	}
}

func allocateJobNumber() int {
	// 从1开始找， 找到第一个不在 jobs map中的编号
	num := 1
	for {
		if _, exists := jobs[num]; !exists {
			return num
		}
		num++
	}
}

func getJobMarkers() (latestNum, lastNum int, numbers []int) {
	for num := range jobs {
		if num > latestNum {
			lastNum = latestNum
			latestNum = num
		} else if num > lastNum {
			lastNum = num
		}
	}
	numbers = make([]int, 0, len(jobs))
	for num := range jobs {
		numbers = append(numbers, num)
	}
	slices.Sort(numbers)
	return
}

func reapDoneJobs(w io.Writer) {
	if len(jobs) == 0 {
		return
	}

	// 更新所有任务的状态
	for _, job := range jobs {
		if job.Status == "Running" && job.Process != nil {
			if runtime.GOOS != "windows" {
				if err := job.Process.Signal(syscall.Signal(0)); err != nil {
					job.Status = "Done"
				}
			}
		}
	}

	latestNum, lastNum, numbers := getJobMarkers()

	var doneJobs []int
	for _, num := range numbers {
		job := jobs[num]
		if job.Status != "Done" {
			continue
		}
		marker := " "
		switch num {
		case latestNum:
			marker = "+"
		case lastNum:
			marker = "-"
		}
		fmt.Fprintf(w, "[%d]%s  %-24s%s\n", num, marker, "Done", job.Command)
		doneJobs = append(doneJobs, num)
	}
	for _, num := range doneJobs {
		delete(jobs, num)
	}
}

func builtinJobs(w io.Writer) {
	if len(jobs) == 0 {
		return
	}
	latestNum, lastNum, numbers := getJobMarkers()

	var doneJobs []int
	for _, num := range numbers {
		marker := " "
		switch num {
		case latestNum:
			marker = "+"
		case lastNum:
			marker = "-"
		}
		job := jobs[num]
		status := "Running"
		suffix := " &"
		if job.Status == "Done" {
			status = "Done"
			suffix = ""
			doneJobs = append(doneJobs, num)
		}
		fmt.Fprintf(w, "[%d]%s  %-24s%s%s\n", num, marker, status, job.Command, suffix)
	}
	for _, num := range doneJobs {
		delete(jobs, num)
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

func builtinEcho(args []string, w io.Writer) {
	fmt.Fprintln(w, strings.Join(args[1:], " "))
}

func parseArgs(input string) []string {
	var args []string
	var current strings.Builder
	inSingleQuote := false
	inDoubleQuote := false
	hasArg := false
	for i := 0; i < len(input); i++ {
		ch := input[i]
		if inSingleQuote {
			if ch == '\'' {
				inSingleQuote = false
				hasArg = true
			} else {
				current.WriteByte(ch)
			}
		} else if inDoubleQuote {
			if ch == '\\' && i+1 < len(input) {
				next := input[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' || next == '\n' {
					i++
					current.WriteByte(next)
					continue
				}
			}
			if ch == '"' {
				inDoubleQuote = false
				hasArg = true
			} else {
				current.WriteByte(ch)
			}
		} else {
			switch ch {
			case '\'':
				inSingleQuote = true
				hasArg = true
			case '"':
				inDoubleQuote = true
				hasArg = true
			case '\\':
				if i+1 < len(input) {
					i++
					current.WriteByte(input[i])
				} else {
					current.WriteByte('\\')
				}
				hasArg = true
			case ' ', '\t':
				if hasArg || current.Len() > 0 {
					args = append(args, current.String())
					current.Reset()
					hasArg = false
				}
			case '>':
				if hasArg || current.Len() > 0 {
					args = append(args, current.String())
					current.Reset()
					hasArg = false
				}
				if i+1 < len(input) && input[i+1] == '>' {
					args = append(args, ">>")
					i++
				} else {
					args = append(args, ">")
				}
			default:
				current.WriteByte(ch)
			}
		}
	}
	if hasArg || current.Len() > 0 {
		args = append(args, current.String())
	}
	return args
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

func builtinPwd(w io.Writer) {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Println("pwd: error")
		return
	}
	fmt.Fprintln(w, cwd)
}

// ==================handle type command========================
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

func isExecutable(path string) bool {
	file, err := os.Stat(path)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return file.Mode().Perm()&0o111 != 0
}

func executeExternalCommand(args []string, builtins map[string]bool, w io.Writer, stderr io.Writer, isBackground bool) {
	if len(args) == 0 {
		return
	}
	command := args[0]
	cmdArgs := args[1:]
	if builtins[command] {
		fmt.Printf("%s is a shell builtin\n", command)
		return
	}
	fullPath := findExecutable(command)
	if fullPath == "" {
		fmt.Printf("%s: not found\n", command)
		return
	}

	cmd := exec.Command(fullPath, cmdArgs...)
	cmd.Args = append([]string{command}, cmdArgs...)
	cmd.Stdout = w
	cmd.Stderr = stderr

	if isBackground {
		err := cmd.Start()
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", command, err)
			return
		}
		jobNumber := allocateJobNumber()
		job := &Job{
			Number:  jobNumber,
			PID:     cmd.Process.Pid,
			Command: strings.Join(args, " "),
			Process: cmd.Process,
		}
		go func(job *Job) {
			_, _ = job.Process.Wait() // 等待进程结束
			job.Status = "Done"       // 无论结果如何，进程已结束

		}(job)
		jobs[jobNumber] = job // 使用分配的编号
		fmt.Fprintf(w, "[%d] %d\n", job.Number, job.PID)
	} else {
		_ = cmd.Run()
	}

}

func findExecutable(target string) string {
	pathEnv := os.Getenv("PATH")
	if pathEnv == "" {
		return ""
	}
	for dir := range strings.SplitSeq(pathEnv, string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}
		fullPath := filepath.Join(dir, target)
		// for windows
		if runtime.GOOS == "windows" {
			candidates := []string{fullPath, fullPath + ".exe", fullPath + ".bat", fullPath + ".cmd"}
			for _, candidate := range candidates {
				if isExecutable(candidate) {
					return candidate
				}
			}
		} else if isExecutable(fullPath) {
			return fullPath
		}
	}
	return ""
}

func parseRedirect(args []string) (cmdArgs []string, redirectFile string, hasRedirect bool, isStderr bool, isAppend bool) {
	for i, arg := range args {
		if arg == ">" || arg == ">>" {
			if i+1 < len(args) {
				cmdArgs = args[:i]
				redirectFile = args[i+1]
				hasRedirect = true
				isAppend = (arg == ">>")

				// 检查 > 前面是不是元素1, 1> == > （重定向stdout）
				// 检查 > 前面是不是元素2,（重定向stderr）
				if len(cmdArgs) > 0 {
					last := cmdArgs[len(cmdArgs)-1]
					if last == "1" || last == "2" {
						isStderr = (last == "2")
						cmdArgs = cmdArgs[:len(cmdArgs)-1]
					}
				}
				return
			}
			break
		}
	}
	return args, "", false, false, false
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
