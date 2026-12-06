package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/xiaomomini/inkflow-studio/internal/store"
)

type board struct {
	Name string `json:"name"`
	Algo string `json:"algo"`
	Rows []row  `json:"rows"`
}
type row struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Read  int64  `json:"read"`
	Shelf int64  `json:"shelf"`
	Rank  int    `json:"rank"`
}
type snapshotFile struct {
	GeneratedAt string          `json:"generated_at"`
	Boards      []board         `json:"boards"`
	Books       json.RawMessage `json:"books"`
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	source := fs.String("source", defaultSource(), "path to fanqie api data dir")
	top := fs.Int("top", 10, "how many rows")
	_ = fs.Parse(os.Args[2:])

	db, err := store.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, "db:", err)
		os.Exit(1)
	}
	defer db.Close()

	switch cmd {
	case "init":
		fmt.Println("initialized:", store.Path())
	case "sync":
		n, days, err := syncData(db, *source)
		if err != nil {
			fmt.Fprintln(os.Stderr, "sync:", err)
			os.Exit(1)
		}
		fmt.Printf("synced %d rows across %d days -> %s\n", n, days, store.Path())
	case "topic":
		if err := showTopic(db, *top); err != nil {
			fmt.Fprintln(os.Stderr, "topic:", err)
			os.Exit(1)
		}
	case "status":
		rows, err := db.Query("SELECT id, title, current_step, status FROM books ORDER BY id DESC LIMIT 20")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer rows.Close()
		empty := true
		for rows.Next() {
			var id int
			var title, step, st string
			rows.Scan(&id, &title, &step, &st)
			fmt.Printf("%3d  %-10s %-12s %s\n", id, step, st, title)
			empty = false
		}
		if empty {
			fmt.Println("no books yet")
		}
	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Println("usage: inkflow <init|sync|topic|status> [--source DIR] [--top N]")
}

func defaultSource() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "projects", "fanqie-rank-scout", "docs", "data", "api")
}

func syncData(db *store.DB, src string) (int, int, error) {
	files, _ := filepath.Glob(filepath.Join(src, "history", "*.json"))
	if latest := filepath.Join(src, "latest.json"); fileExists(latest) {
		files = append(files, latest)
	}
	total := 0
	days := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var sf snapshotFile
		if json.Unmarshal(b, &sf) != nil || len(sf.GeneratedAt) < 10 {
			continue
		}
		day := sf.GeneratedAt[:10]
		days[day] = true
		if len(sf.Boards) > 0 {
			for _, bd := range sf.Boards {
				name := bd.Name
				if name == "" {
					name = bd.Algo
				}
				for _, r := range bd.Rows {
					if r.ID == "" {
						continue
					}
					_, err := db.Exec(`INSERT OR REPLACE INTO snapshots
						(day, board, book_ext_id, title, read_uv, shelf, rank) VALUES (?,?,?,?,?,?,?)`,
						day, name, r.ID, r.Title, r.Read, r.Shelf, r.Rank)
					if err == nil {
						total++
					}
				}
			}
			continue
		}
		var books map[string][]any
		if json.Unmarshal(sf.Books, &books) != nil {
			continue
		}
		for id, v := range books {
			if len(v) < 1 {
				continue
			}
			read := toInt(v[0])
			var shelf int64
			var title string
			var rank int
			if len(v) > 1 {
				shelf = toInt(v[1])
			}
			if len(v) > 2 {
				title, _ = v[2].(string)
			}
			if len(v) > 4 {
				rank = int(toInt(v[4]))
			}
			_, err := db.Exec(`INSERT OR REPLACE INTO snapshots
				(day, board, book_ext_id, title, read_uv, shelf, rank) VALUES (?,?,?,?,?,?,?)`,
				day, "all", id, title, read, shelf, rank)
			if err == nil {
				total++
			}
		}
	}
	return total, len(days), nil
}

func toInt(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}

func showTopic(db *store.DB, top int) error {
	var day string
	if err := db.QueryRow("SELECT COALESCE(MAX(day),'') FROM snapshots").Scan(&day); err != nil || day == "" {
		return fmt.Errorf("no snapshot data yet: run `inkflow sync`")
	}
	rows, err := db.Query(`SELECT MAX(title), MAX(read_uv), MAX(shelf), MIN(rank), MAX(board)
		FROM snapshots WHERE day=? GROUP BY book_ext_id ORDER BY MAX(read_uv) DESC LIMIT ?`, day, top)
	if err != nil {
		return err
	}
	defer rows.Close()
	fmt.Println("snapshot", day)
	for rows.Next() {
		var title, bd string
		var read, shelf int64
		var rank int
		rows.Scan(&title, &read, &shelf, &rank, &bd)
		rate := 0.0
		if read > 0 {
			rate = float64(shelf) / float64(read) * 100
		}
		fmt.Printf("  %-8s %-24s 在读 %9d 加架 %4.1f%%\n", trim(bd, 8), trim(title, 24), read, rate)
	}
	return nil
}

func trim(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
