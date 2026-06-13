package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"syscall"
)

type Job struct {
	Number  int    // 任务编号 [1], [2] ...
	PID     int    // 进程 ID
	Command string //命令字符串
	Process *os.Process
	Status  string
}

var jobs = make(map[int]*Job) // 全局job列表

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
