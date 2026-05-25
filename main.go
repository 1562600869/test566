package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Task struct {
	ID        int       `json:"id"`
	Title     string    `json:"title"`
	Project   string    `json:"project"`
	Priority  string    `json:"priority"`
	Done      bool      `json:"done"`
	CreatedAt time.Time `json:"created_at"`
}

type Tasks []Task

const (
	dataFile = ".tasks.json"
)

var priorityOrder = map[string]int{
	"high":   3,
	"medium": 2,
	"low":    1,
}

func getDataPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, dataFile), nil
}

func loadTasks() (Tasks, error) {
	path, err := getDataPath()
	if err != nil {
		return nil, err
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Tasks{}, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var tasks Tasks
	if len(data) == 0 {
		return Tasks{}, nil
	}

	err = json.Unmarshal(data, &tasks)
	if err != nil {
		return nil, err
	}

	return tasks, nil
}

func saveTasks(tasks Tasks) error {
	path, err := getDataPath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return err
	}

	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}

	return os.Rename(tmpPath, path)
}

func nextID(tasks Tasks) int {
	max := 0
	for _, t := range tasks {
		if t.ID > max {
			max = t.ID
		}
	}
	return max + 1
}

func validatePriority(p string) bool {
	_, ok := priorityOrder[p]
	return ok
}

func addTask(title, project, priority string) error {
	if title == "" {
		return fmt.Errorf("任务标题不能为空")
	}
	if !validatePriority(priority) {
		return fmt.Errorf("优先级只能是 high, medium, low")
	}

	tasks, err := loadTasks()
	if err != nil {
		return err
	}

	task := Task{
		ID:        nextID(tasks),
		Title:     title,
		Project:   project,
		Priority:  priority,
		Done:      false,
		CreatedAt: time.Now(),
	}

	tasks = append(tasks, task)
	if err := saveTasks(tasks); err != nil {
		return err
	}

	fmt.Printf("已添加任务 #%d: %s\n", task.ID, task.Title)
	return nil
}

func listTasks(projectFilter string) error {
	tasks, err := loadTasks()
	if err != nil {
		return err
	}

	var pending Tasks
	for _, t := range tasks {
		if t.Done {
			continue
		}
		if projectFilter != "" && t.Project != projectFilter {
			continue
		}
		pending = append(pending, t)
	}

	sort.Slice(pending, func(i, j int) bool {
		return priorityOrder[pending[i].Priority] > priorityOrder[pending[j].Priority]
	})

	if len(pending) == 0 {
		if projectFilter != "" {
			fmt.Printf("项目 [%s] 没有未完成的任务\n", projectFilter)
		} else {
			fmt.Println("没有未完成的任务")
		}
		return nil
	}

	if projectFilter != "" {
		fmt.Printf("项目 [%s] 的未完成任务:\n", projectFilter)
	} else {
		fmt.Println("未完成任务:")
	}

	for _, t := range pending {
		status := " "
		switch t.Priority {
		case "high":
			status = "H"
		case "medium":
			status = "M"
		case "low":
			status = "L"
		}
		fmt.Printf("#%-4d [%s] %-20s  %s\n", t.ID, status, t.Project, t.Title)
	}

	return nil
}

func doneTask(idStr string) error {
	id, err := strconv.Atoi(idStr)
	if err != nil {
		return fmt.Errorf("无效的任务ID: %s", idStr)
	}

	tasks, err := loadTasks()
	if err != nil {
		return err
	}

	found := false
	for i := range tasks {
		if tasks[i].ID == id {
			if tasks[i].Done {
				return fmt.Errorf("任务 #%d 已经完成了", id)
			}
			tasks[i].Done = true
			found = true
			fmt.Printf("任务 #%d 已标记为完成: %s\n", id, tasks[i].Title)
			break
		}
	}

	if !found {
		return fmt.Errorf("找不到任务 #%d", id)
	}

	return saveTasks(tasks)
}

func showStats() error {
	tasks, err := loadTasks()
	if err != nil {
		return err
	}

	type projectStat struct {
		total    int
		done     int
		priority map[string]int
	}

	stats := make(map[string]*projectStat)
	all := &projectStat{priority: make(map[string]int)}
	stats["_all_"] = all

	for _, t := range tasks {
		if _, ok := stats[t.Project]; !ok {
			stats[t.Project] = &projectStat{priority: make(map[string]int)}
		}
		ps := stats[t.Project]
		ps.total++
		all.total++
		if t.Done {
			ps.done++
			all.done++
		}
		ps.priority[t.Priority]++
		all.priority[t.Priority]++
	}

	fmt.Println("项目统计:")
	fmt.Println(strpad("-", 80))
	fmt.Printf("%-20s  %8s  %8s  %8s  %8s  %8s  %8s\n",
		"项目", "总任务", "已完成", "完成率", "高优", "中优", "低优")
	fmt.Println(strpad("-", 80))

	keys := make([]string, 0, len(stats))
	for k := range stats {
		if k != "_all_" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	for _, k := range keys {
		ps := stats[k]
		rate := 0.0
		if ps.total > 0 {
			rate = float64(ps.done) / float64(ps.total) * 100
		}
		fmt.Printf("%-20s  %8d  %8d  %7.1f%%  %8d  %8d  %8d\n",
			k, ps.total, ps.done, rate,
			ps.priority["high"], ps.priority["medium"], ps.priority["low"])
	}

	fmt.Println(strpad("-", 80))
	rate := 0.0
	if all.total > 0 {
		rate = float64(all.done) / float64(all.total) * 100
	}
	fmt.Printf("%-20s  %8d  %8d  %7.1f%%  %8d  %8d  %8d\n",
		"总计", all.total, all.done, rate,
		all.priority["high"], all.priority["medium"], all.priority["low"])

	return nil
}

func strpad(s string, n int) string {
	result := ""
	for i := 0; i < n; i++ {
		result += s
	}
	return result
}

func printUsage() {
	fmt.Println("任务管理工具 - 使用 Go 标准库构建")
	fmt.Println()
	fmt.Println("用法:")
	fmt.Println("  go run main.go add '任务标题' --project <项目名> --priority <high|medium|low>")
	fmt.Println("  go run main.go list [--project <项目名>]")
	fmt.Println("  go run main.go done <任务ID>")
	fmt.Println("  go run main.go stats")
	fmt.Println()
	fmt.Println("命令:")
	fmt.Println("  add    添加新任务")
	fmt.Println("  list   列出未完成任务（按优先级排序）")
	fmt.Println("  done   标记任务完成")
	fmt.Println("  stats  显示各项目统计")
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "add":
		var title string
		var flagArgs []string
		for i := 0; i < len(args); i++ {
			if strings.HasPrefix(args[i], "-") {
				flagArgs = append(flagArgs, args[i])
				if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") &&
					(args[i] == "--project" || args[i] == "-project" ||
						args[i] == "--priority" || args[i] == "-priority") {
					i++
					flagArgs = append(flagArgs, args[i])
				}
			} else if title == "" {
				title = args[i]
			}
		}

		addCmd := flag.NewFlagSet("add", flag.ExitOnError)
		project := addCmd.String("project", "", "项目名称")
		priority := addCmd.String("priority", "medium", "优先级: high, medium, low")
		addCmd.Parse(flagArgs)

		if err := addTask(title, *project, *priority); err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v\n", err)
			os.Exit(1)
		}

	case "list":
		listCmd := flag.NewFlagSet("list", flag.ExitOnError)
		project := listCmd.String("project", "", "项目名称过滤")
		listCmd.Parse(args)

		if err := listTasks(*project); err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v\n", err)
			os.Exit(1)
		}

	case "done":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "错误: 请提供任务ID")
			fmt.Fprintln(os.Stderr, "用法: go run main.go done <任务ID>")
			os.Exit(1)
		}
		if err := doneTask(args[0]); err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v\n", err)
			os.Exit(1)
		}

	case "stats":
		if err := showStats(); err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v\n", err)
			os.Exit(1)
		}

	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n", cmd)
		fmt.Println()
		printUsage()
		os.Exit(1)
	}
}
