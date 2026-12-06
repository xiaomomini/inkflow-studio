package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"github.com/xiaomomini/inkflow-studio/internal/config"
	"github.com/xiaomomini/inkflow-studio/internal/outline"
	"github.com/xiaomomini/inkflow-studio/internal/setting"
	"github.com/xiaomomini/inkflow-studio/internal/store"
	"github.com/xiaomomini/inkflow-studio/internal/web"
	"github.com/xiaomomini/inkflow-studio/internal/write"
)

// version is injected at build time via -ldflags "-X main.version=...".
var version = "dev"

type board struct {
	Name string `json:"name"`
	Algo any    `json:"algo"`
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
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Println("inkflow", version)
			return
		}
	}
	args := os.Args
	if len(args) < 2 {
		// Double-clicking the binary must start the app, not print usage and exit.
		args = []string{args[0], "serve"}
	}
	cmd := args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	source := fs.String("source", defaultSource(), "path to fanqie api data dir")
	top := fs.Int("top", 10, "how many rows")
	title := fs.String("title", "", "book title")
	genre := fs.String("genre", "", "book genre")
	volumes := fs.Int("volumes", 3, "number of volumes")
	chapters := fs.Int("chapters", 10, "chapters per volume")
	force := fs.Bool("force", false, "overwrite chapters that already have content")
	port := fs.Int("port", 8420, "local web server port")
	noOpen := fs.Bool("no-open", false, "do not open browser automatically")
	_ = fs.Parse(args[2:])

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
		summary := syncDataSummary(db, *source)
		if err := summary.err(); err != nil {
			fmt.Fprintf(os.Stderr, "sync: %v (synced %d rows, skipped %d)\n", err, summary.rows, summary.skipped)
			os.Exit(1)
		}
		fmt.Printf("synced %d rows across %d days (skipped %d) -> %s\n", summary.rows, len(summary.days), summary.skipped, store.Path())
	case "topic":
		if err := showTopic(db, *top); err != nil {
			fmt.Fprintln(os.Stderr, "topic:", err)
			os.Exit(1)
		}
	case "setting":
		if *title == "" || *genre == "" {
			fmt.Fprintln(os.Stderr, "setting: --title and --genre are required")
			os.Exit(1)
		}
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintln(os.Stderr, "config:", err)
			os.Exit(1)
		}
		content, _, err := setting.Run(context.Background(), db, cfg, *title, *genre, nil)
		if err != nil {
			fmt.Fprintln(os.Stderr, "setting:", err)
			os.Exit(1)
		}
		fmt.Println(content)
	case "outline":
		if *title == "" {
			fmt.Fprintln(os.Stderr, "outline: --title is required")
			os.Exit(1)
		}
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintln(os.Stderr, "config:", err)
			os.Exit(1)
		}
		entries, err := outline.Run(context.Background(), db, cfg, *title, *volumes, *chapters, nil)
		if err != nil {
			fmt.Fprintln(os.Stderr, "outline:", err)
			os.Exit(1)
		}
		printOutline(entries)
	case "write":
		if *title == "" {
			fmt.Fprintln(os.Stderr, "write: --title is required")
			os.Exit(1)
		}
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintln(os.Stderr, "config:", err)
			os.Exit(1)
		}
		results, err := write.Run(context.Background(), db, cfg, *title, *chapters, *force, nil)
		if err != nil {
			fmt.Fprintln(os.Stderr, "write:", err)
			os.Exit(1)
		}
		printWriteResults(results)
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
	case "serve":
		if *port < 1 || *port > 65535 {
			fmt.Fprintln(os.Stderr, "serve: --port must be between 1 and 65535")
			os.Exit(1)
		}
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintln(os.Stderr, "config:", err)
			os.Exit(1)
		}
		if err := serve(db, cfg, *port, *noOpen); err != nil {
			fmt.Fprintln(os.Stderr, "serve:", err)
			os.Exit(1)
		}
	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Println("usage: inkflow <init|sync|topic|setting|outline|write|status|serve> [--source DIR] [--top N] [--title NAME --genre GENRE] [--volumes N --chapters N] [--force] [--port 8420] [--no-open]")
}

func serve(db *store.DB, cfg config.Config, port int, noOpen bool) error {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	url := "http://" + addr
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           web.NewHandler(db, cfg),
		ReadHeaderTimeout: 10 * time.Second,
	}
	fmt.Println(url)
	if !noOpen {
		openBrowser(url)
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)

	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()

	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-sig:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			return err
		}
		err := <-done
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func openBrowser(url string) {
	cmd := exec.Command("xdg-open", url)
	if err := cmd.Start(); err == nil {
		go cmd.Wait()
	}
}

func printWriteResults(results []write.Result) {
	total := 0
	for _, r := range results {
		fmt.Printf("%d %s %d\n", r.Seq, r.Title, r.WordCount)
		total += r.WordCount
	}
	fmt.Printf("总字数：%d\n", total)
}

func printOutline(entries []outline.Entry) {
	sorted := append([]outline.Entry(nil), entries...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Volume != sorted[j].Volume {
			return sorted[i].Volume < sorted[j].Volume
		}
		return sorted[i].Seq < sorted[j].Seq
	})

	counts := make(map[int]int)
	for _, e := range sorted {
		counts[e.Volume]++
	}
	volumes := make([]int, 0, len(counts))
	for v := range counts {
		volumes = append(volumes, v)
	}
	sort.Ints(volumes)

	fmt.Printf("outline: %d 卷 / %d 章\n", len(volumes), len(sorted))
	for _, v := range volumes {
		fmt.Printf("卷 %d：%d 章\n", v, counts[v])
		shown := 0
		for _, e := range sorted {
			if e.Volume != v {
				continue
			}
			fmt.Printf("  %d. %s — %s\n", e.Seq, e.Title, e.Summary)
			shown++
			if shown == 3 {
				break
			}
		}
	}
}

func defaultSource() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "projects", "fanqie-rank-scout", "docs", "data", "api")
}

type syncSummary struct {
	rows       int
	days       map[string]struct{}
	skipped    int
	errorCount int
	firstErr   error
}

func (s *syncSummary) addError(err error) {
	s.errorCount++
	if s.firstErr == nil {
		s.firstErr = err
	}
}

func (s syncSummary) err() error {
	if s.firstErr == nil {
		return nil
	}
	return fmt.Errorf("encountered %d sync error(s): %w", s.errorCount, s.firstErr)
}

func syncData(db *store.DB, src string) (int, int, error) {
	summary := syncDataSummary(db, src)
	return summary.rows, len(summary.days), summary.err()
}

func syncDataSummary(db *store.DB, src string) syncSummary {
	summary := syncSummary{days: make(map[string]struct{})}
	files, err := filepath.Glob(filepath.Join(src, "history", "*.json"))
	if err != nil {
		summary.addError(fmt.Errorf("find snapshot files in %q: %w", src, err))
		return summary
	}
	if latest := filepath.Join(src, "latest.json"); fileExists(latest) {
		files = append(files, latest)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			summary.addError(fmt.Errorf("read %s: %w", f, err))
			continue
		}
		if len(bytes.TrimSpace(b)) == 0 {
			summary.skipped++
			continue
		}
		var object map[string]json.RawMessage
		if err := json.Unmarshal(b, &object); err != nil {
			var value any
			if json.Unmarshal(b, &value) == nil {
				summary.skipped++
				continue
			}
			summary.addError(fmt.Errorf("parse %s: %w", f, err))
			continue
		}
		if len(object) == 0 {
			summary.skipped++
			continue
		}
		var sf snapshotFile
		if err := json.Unmarshal(b, &sf); err != nil {
			summary.addError(fmt.Errorf("parse %s: %w", f, err))
			continue
		}
		if len(sf.GeneratedAt) < 10 {
			summary.skipped++
			continue
		}
		if len(sf.Boards) == 0 {
			books := bytes.TrimSpace(sf.Books)
			if len(books) == 0 || bytes.Equal(books, []byte("null")) {
				summary.skipped++
				continue
			}
		}
		day := sf.GeneratedAt[:10]
		summary.days[day] = struct{}{}
		if len(sf.Boards) > 0 {
			for _, bd := range sf.Boards {
				name := bd.Name
				if name == "" && bd.Algo != nil {
					name = fmt.Sprint(bd.Algo)
				}
				for _, r := range bd.Rows {
					if r.ID == "" {
						continue
					}
					_, err := db.Exec(`INSERT OR REPLACE INTO snapshots
						(day, board, book_ext_id, title, read_uv, shelf, rank) VALUES (?,?,?,?,?,?,?)`,
						day, name, r.ID, r.Title, r.Read, r.Shelf, r.Rank)
					if err != nil {
						summary.addError(fmt.Errorf("insert snapshot from %s (book %q): %w", f, r.ID, err))
						continue
					}
					summary.rows++
				}
			}
			continue
		}
		var books map[string][]any
		if err := json.Unmarshal(sf.Books, &books); err != nil {
			summary.addError(fmt.Errorf("parse books in %s: %w", f, err))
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
			if err != nil {
				summary.addError(fmt.Errorf("insert snapshot from %s (book %q): %w", f, id, err))
				continue
			}
			summary.rows++
		}
	}
	return summary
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
	rows, err := db.Query(`SELECT title, read_uv, shelf, rank, board
		FROM (
			SELECT COALESCE(title, '') AS title,
				   COALESCE(read_uv, 0) AS read_uv,
				   COALESCE(shelf, 0) AS shelf,
				   COALESCE(rank, 0) AS rank,
				   board,
				   ROW_NUMBER() OVER (
					   PARTITION BY book_ext_id
					   ORDER BY read_uv DESC,
								CASE WHEN rank IS NULL THEN 1 ELSE 0 END,
								rank ASC,
								board ASC
				   ) AS row_num
			FROM snapshots
			WHERE day=?
		)
		WHERE row_num=1
		ORDER BY read_uv DESC, rank ASC, board ASC
		LIMIT ?`, day, top)
	if err != nil {
		return err
	}
	defer rows.Close()
	fmt.Println("snapshot", day)
	for rows.Next() {
		var title, bd string
		var read, shelf int64
		var rank int
		if err := rows.Scan(&title, &read, &shelf, &rank, &bd); err != nil {
			return err
		}
		rate := 0.0
		if read > 0 {
			rate = float64(shelf) / float64(read) * 100
		}
		fmt.Printf("  %-8s %-24s 在读 %9d 加架 %4.1f%%\n", trim(bd, 8), trim(title, 24), read, rate)
	}
	return rows.Err()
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
