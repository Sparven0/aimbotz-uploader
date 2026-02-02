package main



import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
"strconv"

	"golang.org/x/sys/windows/registry"
)

const API_ENDPOINT = "https://imviperformance.duckdns.org/aimbotz"

type AimbotzSession struct {
	Player    string   `json:"player"`
	Kills     *int     `json:"kills,omitempty"`
	Time      string   `json:"time,omitempty"`
	KPM       *float64 `json:"kpm,omitempty"`
	Shots     *int     `json:"shots,omitempty"`
	Accuracy  *float64 `json:"accuracy,omitempty"`
	RawLine   string   `json:"raw_line"`
	Timestamp string   `json:"timestamp"`
}



func getSteamPath() (string, error) {
	key, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Valve\Steam`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return "", err
	}
	defer key.Close()

	path, _, err := key.GetStringValue("SteamPath")
	if err != nil {
		return "", err
	}
	return path, nil
}

func findConsoleLog() (string, error) {
	steamPath, err := getSteamPath()
	if err != nil {
		return "", err
	}

	// All Steam libraries live here
	libraryFile := filepath.Join(steamPath, "steamapps", "libraryfolders.vdf")

	data, err := os.ReadFile(libraryFile)
	if err != nil {
		return "", fmt.Errorf("failed to read libraryfolders.vdf: %w", err)
	}

	libraries := parseSteamLibraries(string(data))

	// Always include the main Steam path itself
	libraries = append(libraries, steamPath)

	for _, lib := range libraries {
		logPath := filepath.Join(
			lib,
			"steamapps",
			"common",
			"Counter-Strike Global Offensive",
			"game",
			"csgo",
			"console.log",
		)

		if _, err := os.Stat(logPath); err == nil {
			return logPath, nil
		}
	}

	return "", fmt.Errorf("CS2 console.log not found in any Steam library")
}
func parseSteamLibraries(vdf string) []string {
	var libs []string

	// Matches: "path"    "D:\\SteamLibrary"
	re := regexp.MustCompile(`"path"\s*"([^"]+)"`)

	matches := re.FindAllStringSubmatch(vdf, -1)
	for _, m := range matches {
		path := strings.ReplaceAll(m[1], `\\`, `\`)
		libs = append(libs, path)
	}

	return libs
}







func parseLatestAimbotzLines(lines []string, limit int) []AimbotzSession {
	reSession := regexp.MustCompile(
		`TIME:\s*([\d:.]+)\s*\|\s*KILLS:\s*(\d+)\s*\|\s*KPM:\s*([\d.]+)\s*\|\s*SHOTS:\s*(\d+)`,
	)
	reGamer := regexp.MustCompile(`\[\w+\]\s+([^:]+):`)

	var sessions []AimbotzSession

	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], "[AIM BOTZ CHALLENGE]") {
			session := AimbotzSession{
				RawLine:   lines[i],
				Timestamp: time.Now().UTC().Format(time.RFC3339),
			}

			if m := reSession.FindStringSubmatch(lines[i]); m != nil {
				session.Time = m[1]
				session.Kills = atoiPtr(m[2])
				session.KPM = atofPtr(m[3])
				session.Shots = atoiPtr(m[4])

				if session.Kills != nil && session.Shots != nil && *session.Shots > 0 {
					acc := (float64(*session.Kills) / float64(*session.Shots)) * 100
					session.Accuracy = &acc
				}
			}

			// Look forward for player name, but expand window to 20 lines just in case
			for j := i + 1; j < len(lines) && j < i+20; j++ {
				if m := reGamer.FindStringSubmatch(lines[j]); m != nil {
					session.Player = strings.TrimSpace(m[1])
					break
				}
			}

			sessions = append(sessions, session)

			if len(sessions) >= limit {
				break
			}
		}
	}

	return sessions
}


func atofPtr(s string) *float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return &v
}



func atoiPtr(s string) *int {
	v, _ := strconv.Atoi(s)
	return &v
}

func waitExit() {
	fmt.Println("Press Enter to exit...")
	fmt.Scanln()
}


func upload(session *AimbotzSession) error {
	body, _ := json.Marshal(session)

	resp, err := http.Post(
		API_ENDPOINT,
		"application/json",
		bytes.NewBuffer(body),
	)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("upload failed: %s", resp.Status)
	}
	return nil
}

func main() {
	fmt.Println(" Aimbotz uploader started")

	logPath, err := findConsoleLog()
	if err != nil {
		fmt.Println(" CS:GO console.log not found:", err)
		waitExit()
		return
	}

	fmt.Println("Using CS2 console log at:", logPath)

	data, err := os.ReadFile(logPath)
	if err != nil {
		fmt.Println(" Failed to read console.log:", err)
		waitExit()
		return
	}

	lines := strings.Split(string(data), "\n")
	sessions := parseLatestAimbotzLines(lines, 2)

	if len(sessions) == 0 {
		fmt.Println("⚠ No Aimbotz data found in console.log")
		waitExit()
		return
	}

	for _, session := range sessions {
		fmt.Println("Parsed session:")
		fmt.Printf("%+v\n", session)

		if err := upload(&session); err != nil {
			fmt.Println("Upload error:", err)
		}
	}

	fmt.Println("✔ Aimbotz stats uploaded")
	waitExit()
}
