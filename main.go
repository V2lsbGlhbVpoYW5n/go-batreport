package main

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/V2lsbGlhbVpoYW5n/go-batreport/pkg/upower"
	"github.com/charmbracelet/lipgloss"
	"github.com/godbus/dbus/v5"
)

// All styles with ansi 16 colors
var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("0")).
			Background(lipgloss.Color("4")).
			Padding(0, 1).
			MarginTop(1)

	smallTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("8"))

	labelStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("7")).
			Width(20)

	valueStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15"))

	historyBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("2")).
			Padding(1).
			Margin(1, 0)

	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	warningStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
)

func main() {
	// STAGE INIT
	client, err := upower.NewClient()
	if err != nil {
		log.Fatalf("Error creating upower client: %v", err)
	}
	defer func() { client.Close() }()

	if len(os.Args) > 1 && os.Args[1] == "--list" {
		listDevices(client)
		return
	}

	devices, err := client.EnumerateDevices()
	if err != nil {
		log.Fatalf("Error enumerating devices: %v", err)
	}

	var batteryPath dbus.ObjectPath

	// Try to find a battery device first
	for _, path := range devices {
		if contains(string(path), "battery") {
			batteryPath = path
			break
		}
	}

	// If no battery found, try display device
	if batteryPath == "" {
		displayPath, err := client.GetDisplayDevice()
		if err == nil && displayPath != "" {
			batteryPath = displayPath
		}
	}

	if batteryPath == "" {
		fmt.Println("No battery found.")
		return
	}

	// Allow overriding battery path via command line argument
	if len(os.Args) > 1 && os.Args[1] != "" {
		batteryPath = dbus.ObjectPath(os.Args[1])
	}

	// STAGE FETCH DATA
	info, err := client.GetBatteryInfo(batteryPath)
	if err != nil {
		log.Fatalf("Error getting battery info: %v", err)
	}

	history, err := client.GetHistory(batteryPath, "charge", 3600*24) // Last 1 day
	if err != nil {
		history = nil
	}

	rateHistory, err := client.GetHistory(batteryPath, "rate", 3600*24) // Last 1 day
	if err != nil {
		rateHistory = nil
	}

	// Reverse history to be oldest to newest
	reverseHistory(history)
	reverseHistory(rateHistory)

	// STAGE RENDER REPORT
	renderReport(info, history, rateHistory)
}

func reverseHistory(h []upower.HistoryItem) {
	for i, j := 0, len(h)-1; i < j; i, j = i+1, j-1 {
		h[i], h[j] = h[j], h[i]
	}
}

func listDevices(client *upower.Client) {
	devices, err := client.EnumerateDevices()
	if err != nil {
		log.Fatalf("Error enumerating devices: %v", err)
	}

	displayPath, err := client.GetDisplayDevice()
	if err == nil && displayPath != "" {
		devices = append([]dbus.ObjectPath{displayPath}, devices...)
	}

	fmt.Println(titleStyle.Render("AVAILABLE DEVICES"))
	for _, path := range devices {
		info, err := client.GetBatteryInfo(path)
		if err != nil {
			fmt.Printf("- %s (Error: %v)\n", path, err)
			continue
		}
		name := fmt.Sprintf("%s %s", info.Vendor, info.Model)
		if contains(string(path), "DisplayDevice") {
			name = "Composite Display Device"
		}
		fmt.Printf("- %s (%s)\n", path, name)
	}
}

func contains(s, substr string) bool {
	for i := 0; i < len(s)-len(substr)+1; i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func renderReport(info *upower.BatteryInfo, history []upower.HistoryItem, rateHistory []upower.HistoryItem) {
	fmt.Println(titleStyle.Render("BATTERY REPORT") + " " + valueStyle.Render(info.Path))

	// Time Bar
	barWidth := 60
	filled := int(float64(barWidth) * (info.Percentage / 100.0))
	if filled < 0 {
		filled = 0
	}
	if filled > barWidth {
		filled = barWidth
	}
	barColor := successStyle.GetForeground()
	if info.Percentage < 20 {
		barColor = errorStyle.GetForeground()
	}

	bar := lipgloss.NewStyle().Foreground(barColor).Render(strings.Repeat("█", filled))
	empty := lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render(strings.Repeat("░", barWidth-filled))
	statusText := formatPercentage(info.Percentage)
	if info.State == upower.StateDischarging && info.TimeToEmpty > 0 {
		statusText += fmt.Sprintf(" (%s remaining)", formatDuration(info.TimeToEmpty))
	} else if info.State == upower.StateCharging && info.TimeToFull > 0 {
		statusText += fmt.Sprintf(" (%s until full)", formatDuration(info.TimeToFull))
	}
	fmt.Println(lipgloss.NewStyle().Margin(1, 0).Render(lipgloss.JoinVertical(lipgloss.Left, bar+empty, statusText)))

	// Basic Info
	var basicLines []string
	if info.Model != "" {
		basicLines = append(basicLines, renderLine("Model", info.Model))
	}
	if info.Vendor != "" {
		basicLines = append(basicLines, renderLine("Vendor", info.Vendor))
	}
	if info.Technology != upower.TechnologyUnknown {
		basicLines = append(basicLines, renderLine("Technology", info.Technology.String()))
	}
	basicLines = append(basicLines, renderLine("State", formatState(info.State)))
	basicLines = append(basicLines, renderLine("Percentage", formatPercentage(info.Percentage)))

	// Health & Energy
	var healthLines []string
	if info.EnergyFullDesign > 0 {
		health := (info.EnergyFull / info.EnergyFullDesign) * 100
		healthLines = append(healthLines, renderLine("Health", formatPercentage(health)))
	}
	if info.Capacity > 0 {
		healthLines = append(healthLines, renderLine("Capacity", formatPercentage(info.Capacity)))
	}
	if info.Energy > 0 {
		healthLines = append(healthLines, renderLine("Energy", fmt.Sprintf("%.2f Wh", info.Energy)))
	}
	if info.EnergyFull > 0 {
		healthLines = append(healthLines, renderLine("Energy Full", fmt.Sprintf("%.2f Wh", info.EnergyFull)))
	}
	if info.EnergyFullDesign > 0 {
		healthLines = append(healthLines, renderLine("Energy Design", fmt.Sprintf("%.2f Wh", info.EnergyFullDesign)))
	}
	if info.Voltage > 0 {
		healthLines = append(healthLines, renderLine("Voltage", fmt.Sprintf("%.2f V", info.Voltage)))
	}
	if info.EnergyRate > 0 {
		healthLines = append(healthLines, renderLine("Rate", fmt.Sprintf("%.2f W", info.EnergyRate)))
	}

	deviceCol := lipgloss.JoinVertical(lipgloss.Left, smallTitleStyle.Render("Device Information"), lipgloss.JoinVertical(lipgloss.Left, basicLines...))
	healthCol := lipgloss.JoinVertical(lipgloss.Left, smallTitleStyle.Render("Health & Energy"), lipgloss.JoinVertical(lipgloss.Left, healthLines...))
	fmt.Println(lipgloss.NewStyle().Render(lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(40).Render(deviceCol), healthCol)))

	// History
	historyContent := "No charge history available"
	if len(history) > 0 {
		historyContent = renderLineGraph(history, 50, 8)
	}

	sessionsContent := "No charging sessions found"
	if len(history) > 0 {
		sessionsContent = renderChargingSessions(history)
	}

	historyBox := historyBoxStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		smallTitleStyle.Render("Percentage History (Last 24h)"),
		historyContent,
	))

	fmt.Println(historyBox)
	fmt.Println(smallTitleStyle.Render("Activity History (Last 24h)"))
	fmt.Println(sessionsContent)
	fmt.Println("\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render("Use --list to see all devices or pass a device path as an argument."))
}

func renderLineGraph(history []upower.HistoryItem, width, height int) string {
	if len(history) < 2 {
		return "Not enough data for graph"
	}

	// Use a subset of history to fit width
	data := make([]float64, width)
	step := float64(len(history)-1) / float64(width-1)
	for i := 0; i < width; i++ {
		idx := int(float64(i) * step)
		data[i] = history[idx].Value
	}

	// Find min/max for scaling
	min, max := 100.0, 0.0
	for _, v := range data {
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}
	// Ensure some range
	if max-min < 5 {
		max = min + 5
		if max > 100 {
			max = 100
			min = 95
		}
	}

	// Create grid
	grid := make([][]rune, height)
	for i := range grid {
		grid[i] = make([]rune, width)
		for j := range grid[i] {
			grid[i][j] = ' '
		}
	}

	// Plot points
	for x, v := range data {
		y := int((v - min) / (max - min) * float64(height-1))
		if y < 0 {
			y = 0
		}
		if y >= height {
			y = height - 1
		}
		grid[height-1-y][x] = '•'
	}

	// Render to string
	var result string
	for i, row := range grid {
		// Add Y axis labels
		label := ""
		switch i {
		case 0:
			label = fmt.Sprintf("%3.0f%% ┤", max)
		case height - 1:
			label = fmt.Sprintf("%3.0f%% ┤", min)
		default:
			label = "     │"
		}
		result += labelStyle.Width(7).Render(label)
		result += string(row) + "\n"
	}

	// Add X axis (time)
	startTime := time.Unix(int64(history[0].Time), 0).Format("15:04")
	endTime := time.Unix(int64(history[len(history)-1].Time), 0).Format("15:04")
	xAxis := startTime + " "
	for i := 0; i < width-len(startTime)-len(endTime)-2; i++ {
		xAxis += "─"
	}
	xAxis += " " + endTime
	result += "       " + xAxis

	return result
}

func renderChargingSessions(history []upower.HistoryItem) string {
	type session struct {
		state  upower.DeviceState
		start  time.Time
		end    time.Time
		startP float64
		endP   float64
	}
	var sessions []session
	var current *session

	for _, item := range history {
		state := upower.DeviceState(item.State)
		if current == nil || current.state != state {
			if current != nil {
				sessions = append(sessions, *current)
			}
			current = &session{
				state:  state,
				start:  time.Unix(int64(item.Time), 0),
				startP: item.Value,
			}
		}
		current.end = time.Unix(int64(item.Time), 0)
		current.endP = item.Value
	}
	if current != nil {
		sessions = append(sessions, *current)
	}

	if len(sessions) == 0 {
		return "No activity in the last 24h"
	}

	var lines []string
	// Show last 8 events
	startIdx := 0
	if len(sessions) > 8 {
		startIdx = len(sessions) - 8
	}

	for i := len(sessions) - 1; i >= startIdx; i-- {
		s := sessions[i]
		duration := s.end.Sub(s.start).Round(time.Minute)
		if duration < time.Minute && s.state != upower.StateCharging {
			continue
		}

		var icon string
		var color lipgloss.TerminalColor
		switch s.state {
		case upower.StateCharging:
			icon = "+"
			color = successStyle.GetForeground()
		case upower.StateDischarging:
			icon = "-"
			color = warningStyle.GetForeground()
		case upower.StateFullyCharged:
			icon = "*"
			color = successStyle.GetForeground()
		default:
			continue
		}

		style := lipgloss.NewStyle().Foreground(color)
		durStr := formatDuration(int64(duration.Seconds()))
		line := fmt.Sprintf("%s %s ➜ %s (%s) [%.0f%% ➜ %.0f%%]",
			icon,
			s.start.Format("15:04"),
			s.end.Format("15:04"),
			durStr,
			s.startP,
			s.endP,
		)
		lines = append(lines, style.Render(line))
	}

	if len(lines) == 0 {
		return "No significant activity found"
	}

	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func renderLine(label, value string) string {
	return lipgloss.JoinHorizontal(lipgloss.Left, labelStyle.Render(label+":"), valueStyle.Render(value))
}

func formatState(state upower.DeviceState) string {
	s := state.String()
	switch state {
	case upower.StateCharging:
		return successStyle.Render(s)
	case upower.StateDischarging:
		return warningStyle.Render(s)
	case upower.StateEmpty:
		return errorStyle.Render(s)
	default:
		return s
	}
}

func formatPercentage(p float64) string {
	s := fmt.Sprintf("%.1f%%", p)
	if p > 80 {
		return successStyle.Render(s)
	} else if p > 20 {
		return warningStyle.Render(s)
	}
	return errorStyle.Render(s)
}

func formatDuration(seconds int64) string {
	d := time.Duration(seconds) * time.Second
	h := d / time.Hour
	d -= h * time.Hour
	m := d / time.Minute
	return fmt.Sprintf("%dh %dm", h, m)
}
