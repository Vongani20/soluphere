package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

func main() {
	// Get database connection from environment variables
	dbHost := os.Getenv("DB_HOST")
	dbPort := os.Getenv("DB_PORT")
	dbUser := os.Getenv("DB_USER")
	dbPassword := os.Getenv("DB_PASSWORD")
	dbName := os.Getenv("DB_NAME")

	// Create connection string
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		dbUser, dbPassword, dbHost, dbPort, dbName)

	log.Printf("Connecting to database at %s:%s", dbHost, dbPort)

	// Connect to database with retry logic
	var db *sql.DB
	var err error

	for i := 0; i < 10; i++ {
		db, err = sql.Open("mysql", dsn)
		if err != nil {
			log.Printf("Failed to open database connection (attempt %d): %v", i+1, err)
			time.Sleep(3 * time.Second)
			continue
		}

		// Set connection pool settings
		db.SetMaxOpenConns(25)
		db.SetMaxIdleConns(25)
		db.SetConnMaxLifetime(5 * time.Minute)

		err = db.Ping()
		if err == nil {
			log.Println("Successfully connected to database!")
			break
		}

		log.Printf("Failed to ping database (attempt %d): %v", i+1, err)
		db.Close()
		time.Sleep(3 * time.Second)
	}

	if err != nil {
		log.Fatal("Could not connect to database after multiple attempts")
	}

	defer db.Close()

	// Create table if not exists
	createTableSQL := `
    CREATE TABLE IF NOT EXISTS users (
        id INT AUTO_INCREMENT PRIMARY KEY,
        name VARCHAR(100) NOT NULL,
        email VARCHAR(100) UNIQUE NOT NULL,
        created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
    ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`

	_, err = db.Exec(createTableSQL)
	if err != nil {
		log.Fatal("Failed to create table:", err)
	}

	log.Println("Table 'users' is ready")

	// Setup HTTP routes
	http.HandleFunc("/", homeHandler)
	http.HandleFunc("/users", usersHandler(db))
	http.HandleFunc("/add-user", addUserHandler(db))
	http.HandleFunc("/health", healthHandler(db))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Server starting on port %s...", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

func homeHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, `
    <!DOCTYPE html>
    <html>
    <head>
        <title>Solusphere App</title>
        <style>
            body { font-family: Arial, sans-serif; margin: 40px; }
            h1 { color: #333; }
            ul { list-style-type: none; padding: 0; }
            li { margin: 10px 0; }
            a { color: #0066cc; text-decoration: none; }
            a:hover { text-decoration: underline; }
        </style>
    </head>
    <body>
        <h1>🚀 Solusphere Go MySQL App</h1>
        <p>Database connection is working!</p>
        <p>Try these endpoints:</p>
        <ul>
            <li>📋 <a href="/users">View Users</a></li>
            <li>➕ <a href="/add-user?name=John&email=john@example.com">Add User (John)</a></li>
            <li>💚 <a href="/health">Health Check</a></li>
        </ul>
    </body>
    </html>
    `)
}

func usersHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.Query("SELECT id, name, email, created_at FROM users ORDER BY id DESC")
		if err != nil {
			http.Error(w, "Database error: "+err.Error(), http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		fmt.Fprintf(w, "<html><head><title>Users</title><style>")
		fmt.Fprintf(w, "body { font-family: Arial; margin: 40px; }")
		fmt.Fprintf(w, "table { border-collapse: collapse; width: 100%%; }")
		fmt.Fprintf(w, "th, td { border: 1px solid #ddd; padding: 12px; text-align: left; }")
		fmt.Fprintf(w, "th { background-color: #4CAF50; color: white; }")
		fmt.Fprintf(w, "tr:nth-child(even) { background-color: #f2f2f2; }")
		fmt.Fprintf(w, "</style></head><body>")

		fmt.Fprintf(w, "<h1>Users List</h1>")
		fmt.Fprintf(w, "<table><tr><th>ID</th><th>Name</th><th>Email</th><th>Created At</th></tr>")

		for rows.Next() {
			var id int
			var name, email string
			var createdAt time.Time

			err = rows.Scan(&id, &name, &email, &createdAt)
			if err != nil {
				continue
			}

			fmt.Fprintf(w, "<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td></tr>",
				id, name, email, createdAt.Format("2006-01-02 15:04:05"))
		}

		fmt.Fprintf(w, "</table><br><a href='/'>← Back to Home</a>")
		fmt.Fprintf(w, "</body></html>")
	}
}

func addUserHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		email := r.URL.Query().Get("email")

		if name == "" || email == "" {
			http.Error(w, "Name and email are required", http.StatusBadRequest)
			return
		}

		result, err := db.Exec("INSERT INTO users (name, email) VALUES (?, ?)", name, email)
		if err != nil {
			http.Error(w, "Failed to insert user: "+err.Error(), http.StatusInternalServerError)
			return
		}

		id, _ := result.LastInsertId()

		fmt.Fprintf(w, `<html>
        <head><title>Success</title>
        <style>body { font-family: Arial; margin: 40px; }</style>
        </head><body>
        <h2>✅ User Added Successfully!</h2>
        <p>User ID: %d</p>
        <p>Name: %s</p>
        <p>Email: %s</p>
        <br><a href='/users'>📋 View All Users</a> | <a href='/'>🏠 Back to Home</a>
        </body></html>`, id, name, email)
	}
}

func healthHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Check database connection
		err := db.Ping()
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintf(w, `{"status": "unhealthy", "database": "disconnected", "error": "%s"}`, err.Error())
			return
		}

		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"status": "healthy", "database": "connected"}`)
	}
}
