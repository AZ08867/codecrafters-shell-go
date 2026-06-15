package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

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

func executeExternalCommand(args []string, builtins map[string]bool, w io.Writer, stderr io.Writer, isBackground bool) {
	if len(args) == 0 {
		return
	}
	command := args[0]
	cmdArgs := args[1:]
	if builtins[command] {
		fmt.Fprintf(w, "%s is a shell builtin\n", command)
		return
	}
	fullPath := findExecutable(command)
	if fullPath == "" {
		fmt.Fprintf(stderr, "%s: not found\n", command)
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
			Status:  "Running",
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

func executePipeline(segments [][]string, builtins map[string]bool, stderr io.Writer) {
	if len(segments) < 2 {
		return
	}

	var previousReader *os.File
	var commands []*exec.Cmd
	var builtinWriters []*os.File // 记录内建命令需要关闭的writer
	var builtinWg sync.WaitGroup

	for i, segment := range segments {
		if len(segment) == 0 {
			cleanupPipeline(previousReader, commands, builtinWriters)
			return
		}

		command := segment[0]
		var stdin io.Reader = os.Stdin
		if previousReader != nil {
			stdin = previousReader
		}
		hasNext := i < len(segments)-1

		if builtins[command] {
			var writerFile *os.File
			var out io.Writer = os.Stdout
			var nextReader *os.File
			if hasNext {
				reader, writer, err := os.Pipe()
				if err != nil {
					fmt.Fprintf(stderr, "pipe: %v\n", err)
					cleanupPipeline(previousReader, commands, builtinWriters)
					return
				}
				writerFile = writer
				out = writer
				nextReader = reader
				builtinWriters = append(builtinWriters, writerFile)
			}

			builtinWg.Add(1)
			go func(seg []string, in io.Reader, out io.Writer, closeWriter *os.File) {
				defer builtinWg.Done()
				executeBuiltinInPipeline(seg, builtins, in, out, stderr)
				if closeWriter != nil {
					closeWriter.Close()
				}
				if file, ok := in.(*os.File); ok && file != os.Stdin {
					file.Close()
				}
			}(segment, stdin, out, writerFile)

			previousReader = nextReader
			continue
		}

		fullPath := findExecutable(command)
		if fullPath == "" {
			fmt.Fprintf(stderr, "%s: not found\n", command)
			cleanupPipeline(previousReader, commands, builtinWriters)
			return
		}
		cmdArgs := segment[1:]
		cmd := exec.Command(fullPath, cmdArgs...)
		cmd.Args = append([]string{command}, cmdArgs...)
		cmd.Stderr = stderr
		if previousReader != nil {
			cmd.Stdin = previousReader
		}

		var pipeWriter *os.File
		var nextReader *os.File
		if hasNext {
			reader, writer, err := os.Pipe()
			if err != nil {
				fmt.Fprintf(stderr, "pipe: %v\n", err)
				if previousReader != nil {
					_ = previousReader.Close()
				}
				return
			}
			cmd.Stdout = writer
			pipeWriter = writer
			nextReader = reader
		} else {
			cmd.Stdout = os.Stdout
		}
		if err := cmd.Start(); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", command, err)
			if pipeWriter != nil {
				_ = pipeWriter.Close()
			}
			if nextReader != nil {
				_ = nextReader.Close()
			}
			if previousReader != nil {
				_ = previousReader.Close()
			}
			return
		}
		if pipeWriter != nil {
			_ = pipeWriter.Close()
		}
		if previousReader != nil {
			_ = previousReader.Close()
		}

		commands = append(commands, cmd)
		previousReader = nextReader
	}

	builtinWg.Wait()
	for _, cmd := range commands {
		_ = cmd.Wait()
	}
}

// 统一清理函数
func cleanupPipeline(previousReader *os.File, commands []*exec.Cmd, writers []*os.File) {
	if previousReader != nil {
		previousReader.Close()
	}
	for _, cmd := range commands {
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
	}
	for _, w := range writers {
		w.Close()
	}
}

func executeBuiltinInPipeline(args []string, builtins map[string]bool, stdin io.Reader, stdout io.Writer, stderr io.Writer) {
	cmd := args[0]
	switch cmd {
	case "echo":
		builtinEcho(args, stdout)
	case "pwd":
		builtinPwd(stdout)
	case "type":
		if len(args) < 2 {
			fmt.Fprintln(stderr, "type: missing argument")
		} else {
			builtinType(args[1], builtins, stdout, stderr)
		}
	case "complete":
		builtinComplete(args, stdout, stderr)
	case "jobs":
		builtinJobs(stdout)
	case "cd":
		builtinCd(args, stderr)
	}

}
