package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Member struct {
	ID        int64  `json:"id"`
	Nickname  string `json:"nickname"`
	CreatedAt string `json:"created_at"`
}

type Problem struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Difficulty  string `json:"difficulty"`
	Tags        string `json:"tags"`
	AuthorID    int64  `json:"author_id"`
	AuthorName  string `json:"author_name"`
	CreatedAt   string `json:"created_at"`
}

type Solution struct {
	ID            int64  `json:"id"`
	ProblemID     int64  `json:"problem_id"`
	AuthorID      int64  `json:"author_id"`
	AuthorName    string `json:"author_name"`
	Description   string `json:"description"`
	Language      string `json:"language"`
	CodeSnippet   string `json:"code_snippet"`
	Votes         int    `json:"votes"`
	CanVote       bool   `json:"can_vote"`
	HasVoted      bool   `json:"has_voted"`
	VotedSolution int64  `json:"voted_solution"`
	CreatedAt     string `json:"created_at"`
}

type UserProfile struct {
	Member           *Member `json:"member"`
	ProblemsCount    int     `json:"problems_count"`
	SolutionsCount   int     `json:"solutions_count"`
	Problems         []*Problem `json:"problems"`
}

var db *sql.DB

func initDB() error {
	var err error
	db, err = sql.Open("sqlite3", "./codechallenge.db")
	if err != nil {
		return err
	}

	queries := []string{
		`CREATE TABLE IF NOT EXISTS members (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			nickname TEXT UNIQUE NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS problems (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			description TEXT NOT NULL,
			difficulty TEXT NOT NULL CHECK(difficulty IN ('简单', '中等', '困难')),
			tags TEXT,
			author_id INTEGER NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (author_id) REFERENCES members(id)
		)`,
		`CREATE TABLE IF NOT EXISTS solutions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			problem_id INTEGER NOT NULL,
			author_id INTEGER NOT NULL,
			description TEXT NOT NULL,
			language TEXT NOT NULL,
			code_snippet TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (problem_id) REFERENCES problems(id),
			FOREIGN KEY (author_id) REFERENCES members(id)
		)`,
		DROP TABLE IF EXISTS votes`,
		`CREATE TABLE votes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			voter_nickname TEXT NOT NULL,
			problem_id INTEGER NOT NULL,
			solution_id INTEGER NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(problem_id, voter_nickname),
			FOREIGN KEY (problem_id) REFERENCES problems(id),
			FOREIGN KEY (solution_id) REFERENCES solutions(id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_votes_solution_id ON votes(solution_id)`,
	}

	for _, q := range queries {
		_, err = db.Exec(q)
		if err != nil {
			return err
		}
	}

	return nil
}

func jsonResponse(w http.ResponseWriter, data interface{}, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func errorResponse(w http.ResponseWriter, message string, status int) {
	jsonResponse(w, map[string]string{"error": message}, status)
}

func registerMember(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		errorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Nickname string `json:"nickname"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errorResponse(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	req.Nickname = strings.TrimSpace(req.Nickname)
	if req.Nickname == "" {
		errorResponse(w, "Nickname is required", http.StatusBadRequest)
		return
	}

	result, err := db.Exec("INSERT INTO members (nickname) VALUES (?)", req.Nickname)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint") {
			errorResponse(w, "Nickname already exists", http.StatusConflict)
			return
		}
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()
	member := &Member{
		ID:        id,
		Nickname:  req.Nickname,
		CreatedAt: time.Now().Format(time.RFC3339),
	}

	jsonResponse(w, member, http.StatusCreated)
}

func getMember(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Path[len("/api/members/"):]
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		errorResponse(w, "Invalid member ID", http.StatusBadRequest)
		return
	}

	var member Member
	err = db.QueryRow("SELECT id, nickname, created_at FROM members WHERE id = ?", id).
		Scan(&member.ID, &member.Nickname, &member.CreatedAt)
	if err == sql.ErrNoRows {
		errorResponse(w, "Member not found", http.StatusNotFound)
		return
	}
	if err != nil {
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var problemsCount, solutionsCount int
	db.QueryRow("SELECT COUNT(*) FROM problems WHERE author_id = ?", id).Scan(&problemsCount)
	db.QueryRow("SELECT COUNT(*) FROM solutions WHERE author_id = ?", id).Scan(&solutionsCount)

	rows, err := db.Query(`
		SELECT p.id, p.title, p.description, p.difficulty, p.tags, p.author_id, m.nickname, p.created_at
		FROM problems p
		JOIN members m ON p.author_id = m.id
		WHERE p.author_id = ?
		ORDER BY p.created_at DESC
	`, id)
	if err != nil {
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	problems := []*Problem{}
	for rows.Next() {
		p := &Problem{}
		err := rows.Scan(&p.ID, &p.Title, &p.Description, &p.Difficulty, &p.Tags, &p.AuthorID, &p.AuthorName, &p.CreatedAt)
		if err != nil {
			continue
		}
		problems = append(problems, p)
	}

	profile := &UserProfile{
		Member:         &member,
		ProblemsCount:  problemsCount,
		SolutionsCount: solutionsCount,
		Problems:       problems,
	}

	jsonResponse(w, profile, http.StatusOK)
}

func listMembers(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id, nickname, created_at FROM members ORDER BY created_at DESC")
	if err != nil {
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	members := []*Member{}
	for rows.Next() {
		m := &Member{}
		err := rows.Scan(&m.ID, &m.Nickname, &m.CreatedAt)
		if err != nil {
			continue
		}
		members = append(members, m)
	}

	jsonResponse(w, members, http.StatusOK)
}

func createProblem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		errorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Difficulty  string `json:"difficulty"`
		Tags        string `json:"tags"`
		AuthorID    int64  `json:"author_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errorResponse(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Title == "" || req.Description == "" || req.Difficulty == "" {
		errorResponse(w, "Title, description and difficulty are required", http.StatusBadRequest)
		return
	}

	if req.Difficulty != "简单" && req.Difficulty != "中等" && req.Difficulty != "困难" {
		errorResponse(w, "Invalid difficulty", http.StatusBadRequest)
		return
	}

	var authorName string
	err := db.QueryRow("SELECT nickname FROM members WHERE id = ?", req.AuthorID).Scan(&authorName)
	if err == sql.ErrNoRows {
		errorResponse(w, "Author not found", http.StatusNotFound)
		return
	}
	if err != nil {
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}

	result, err := db.Exec(
		"INSERT INTO problems (title, description, difficulty, tags, author_id) VALUES (?, ?, ?, ?, ?)",
		req.Title, req.Description, req.Difficulty, req.Tags, req.AuthorID,
	)
	if err != nil {
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()
	problem := &Problem{
		ID:          id,
		Title:       req.Title,
		Description: req.Description,
		Difficulty:  req.Difficulty,
		Tags:        req.Tags,
		AuthorID:    req.AuthorID,
		AuthorName:  authorName,
		CreatedAt:   time.Now().Format(time.RFC3339),
	}

	jsonResponse(w, problem, http.StatusCreated)
}

func listProblems(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`
		SELECT p.id, p.title, p.description, p.difficulty, p.tags, p.author_id, m.nickname, p.created_at
		FROM problems p
		JOIN members m ON p.author_id = m.id
		ORDER BY p.created_at DESC
	`)
	if err != nil {
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	problems := []*Problem{}
	for rows.Next() {
		p := &Problem{}
		err := rows.Scan(&p.ID, &p.Title, &p.Description, &p.Difficulty, &p.Tags, &p.AuthorID, &p.AuthorName, &p.CreatedAt)
		if err != nil {
			continue
		}
		problems = append(problems, p)
	}

	jsonResponse(w, problems, http.StatusOK)
}

func getProblem(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/problems/")
	parts := strings.Split(path, "/")
	idStr := parts[0]
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		errorResponse(w, "Invalid problem ID", http.StatusBadRequest)
		return
	}

	var problem Problem
	err = db.QueryRow(`
		SELECT p.id, p.title, p.description, p.difficulty, p.tags, p.author_id, m.nickname, p.created_at
		FROM problems p
		JOIN members m ON p.author_id = m.id
		WHERE p.id = ?
	`, id).Scan(&problem.ID, &problem.Title, &problem.Description, &problem.Difficulty, &problem.Tags, &problem.AuthorID, &problem.AuthorName, &problem.CreatedAt)
	if err == sql.ErrNoRows {
		errorResponse(w, "Problem not found", http.StatusNotFound)
		return
	}
	if err != nil {
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}

	voterNickname := r.URL.Query().Get("voter_nickname")

	var votedSolution int64
	if voterNickname != "" {
		db.QueryRow("SELECT solution_id FROM votes WHERE voter_nickname = ? AND problem_id = ?", voterNickname, id).Scan(&votedSolution)
	}

	rows, err := db.Query(`
		SELECT s.id, s.problem_id, s.author_id, m.nickname, s.description, s.language, s.code_snippet,
		       COUNT(v.id) as votes, s.created_at
		FROM solutions s
		JOIN members m ON s.author_id = m.id
		LEFT JOIN votes v ON s.id = v.solution_id
		WHERE s.problem_id = ?
		GROUP BY s.id
		ORDER BY votes DESC, s.created_at DESC
	`, id)
	if err != nil {
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	solutions := []*Solution{}
	for rows.Next() {
		s := &Solution{}
		err := rows.Scan(&s.ID, &s.ProblemID, &s.AuthorID, &s.AuthorName, &s.Description, &s.Language, &s.CodeSnippet, &s.Votes, &s.CreatedAt)
		if err != nil {
			continue
		}
		s.HasVoted = (votedSolution == s.ID)
		s.VotedSolution = votedSolution
		s.CanVote = (voterNickname != "" && s.AuthorName != voterNickname && votedSolution == 0)
		solutions = append(solutions, s)
	}

	response := map[string]interface{}{
		"problem":   problem,
		"solutions": solutions,
	}

	jsonResponse(w, response, http.StatusOK)
}

func createSolution(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		errorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ProblemID   int64  `json:"problem_id"`
		AuthorID    int64  `json:"author_id"`
		Description string `json:"description"`
		Language    string `json:"language"`
		CodeSnippet string `json:"code_snippet"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errorResponse(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.ProblemID == 0 || req.AuthorID == 0 || req.Description == "" || req.Language == "" || req.CodeSnippet == "" {
		errorResponse(w, "All fields are required", http.StatusBadRequest)
		return
	}

	var authorName string
	err := db.QueryRow("SELECT nickname FROM members WHERE id = ?", req.AuthorID).Scan(&authorName)
	if err == sql.ErrNoRows {
		errorResponse(w, "Author not found", http.StatusNotFound)
		return
	}
	if err != nil {
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}

	result, err := db.Exec(
		"INSERT INTO solutions (problem_id, author_id, description, language, code_snippet) VALUES (?, ?, ?, ?, ?)",
		req.ProblemID, req.AuthorID, req.Description, req.Language, req.CodeSnippet,
	)
	if err != nil {
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()
	solution := &Solution{
		ID:          id,
		ProblemID:   req.ProblemID,
		AuthorID:    req.AuthorID,
		AuthorName:  authorName,
		Description: req.Description,
		Language:    req.Language,
		CodeSnippet: req.CodeSnippet,
		Votes:       0,
		CreatedAt:   time.Now().Format(time.RFC3339),
	}

	jsonResponse(w, solution, http.StatusCreated)
}

func voteSolution(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		errorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		SolutionID   int64  `json:"solution_id"`
		VoterNickname string `json:"voter_nickname"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errorResponse(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.SolutionID == 0 || req.VoterNickname == "" {
		errorResponse(w, "Solution ID and voter nickname are required", http.StatusBadRequest)
		return
	}

	var problemID int64
	var authorNickname string
	err := db.QueryRow("SELECT s.problem_id, m.nickname FROM solutions s JOIN members m ON s.author_id = m.id WHERE s.id = ?", req.SolutionID).Scan(&problemID, &authorNickname)
	if err == sql.ErrNoRows {
		errorResponse(w, "Solution not found", http.StatusNotFound)
		return
	}
	if err != nil {
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if authorNickname == req.VoterNickname {
		errorResponse(w, "Cannot vote for your own solution", http.StatusBadRequest)
		return
	}

	_, err = db.Exec(
		"INSERT INTO votes (voter_nickname, problem_id, solution_id) VALUES (?, ?, ?)",
		req.VoterNickname, problemID, req.SolutionID,
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint") {
			errorResponse(w, "You have already voted for a solution to this problem", http.StatusConflict)
			return
		}
		errorResponse(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var votes int
	db.QueryRow("SELECT COUNT(*) FROM votes WHERE solution_id = ?", req.SolutionID).Scan(&votes)

	jsonResponse(w, map[string]interface{}{"success": true, "votes": votes}, http.StatusOK)
}

func fileServerHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		http.ServeFile(w, r, "./static/index.html")
		return
	}

	http.ServeFile(w, r, "./static"+r.URL.Path)
}

func main() {
	port := flag.Int("port", 5600, "Port to listen on")
	flag.Parse()

	if err := initDB(); err != nil {
		log.Fatal("Failed to initialize database:", err)
	}
	defer db.Close()

	staticDir := "./static"
	if _, err := os.Stat(staticDir); os.IsNotExist(err) {
		os.MkdirAll(staticDir, 0755)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/api/members", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			listMembers(w, r)
		} else if r.Method == http.MethodPost {
			registerMember(w, r)
		} else {
			errorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/members/", getMember)

	mux.HandleFunc("/api/problems", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			listProblems(w, r)
		} else if r.Method == http.MethodPost {
			createProblem(w, r)
		} else {
			errorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/problems/", getProblem)

	mux.HandleFunc("/api/solutions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			createSolution(w, r)
		} else {
			errorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/vote", voteSolution)

	mux.HandleFunc("/", fileServerHandler)

	addr := fmt.Sprintf(":%d", *port)
	log.Printf("Server starting on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
