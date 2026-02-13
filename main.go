package main

import (
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/session"
	"github.com/gofiber/template/html/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type User struct {
	ID        uint           `gorm:"primarykey"`
	Email     string         `gorm:"uniqueIndex;size:255"`
	Password  string         `gorm:"size:255"`
	Name      string         `gorm:"size:100"`
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

var (
	db    *gorm.DB
	store *session.Store
)

func main() {
	var err error

	db, err = gorm.Open(sqlite.Open("sakura_auth.db"), &gorm.Config{})
	if err != nil {
		log.Fatal("Failed to connect database:", err)
	}

	db.AutoMigrate(&User{})

	seedDefaultUser()

	store = session.New(session.Config{
		Expiration:     24 * time.Hour,
		CookieSecure:   false,
		CookieHTTPOnly: true,
	})

	engine := html.New("./templates", ".html")

	app := fiber.New(fiber.Config{
		Views: engine,
	})

	app.Use(logger.New())

	app.Get("/", func(c *fiber.Ctx) error {
		return c.Redirect("/login")
	})

	app.Get("/login", handleLoginPage)
	app.Post("/api/login", handleLogin)

	app.Get("/register", handleRegisterPage)
	app.Post("/api/register", handleRegister)

	app.Post("/api/validate/email", handleValidateEmail)
	app.Post("/api/validate/email-exists", handleValidateEmailExists)

	app.Get("/dashboard", authRequired, handleDashboard)
	app.Post("/logout", handleLogout)

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	log.Printf("🌸 Sakura Dreams Auth starting on port %s", port)
	log.Fatal(app.Listen(":" + port))
}

func seedDefaultUser() {
	var count int64
	db.Model(&User{}).Where("email = ?", "demo@sakura.app").Count(&count)

	if count == 0 {
		hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("demo1234"), bcrypt.DefaultCost)
		user := User{
			Email:    "demo@sakura.app",
			Password: string(hashedPassword),
			Name:     "Sakura Demo",
		}
		db.Create(&user)
		log.Println("🌸 Default user created: demo@sakura.app / demo1234")
	}
}

func handleLoginPage(c *fiber.Ctx) error {
	sess, _ := store.Get(c)
	if sess.Get("user_id") != nil {
		return c.Redirect("/dashboard")
	}
	return c.Render("login", fiber.Map{
		"Title": "Login - Sakura Dreams",
	})
}

func handleLogin(c *fiber.Ctx) error {
	type LoginRequest struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	var req LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "general",
			"message": "Invalid request format",
		})
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	password := strings.TrimSpace(req.Password)

	if email == "" {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "email",
			"message": "Email is required",
		})
	}

	emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	if !emailRegex.MatchString(email) {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "email",
			"message": "Please enter a valid email address",
		})
	}

	if password == "" {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "password",
			"message": "Password is required",
		})
	}

	var user User
	if err := db.Where("email = ?", email).First(&user).Error; err != nil {
		return c.Status(401).JSON(fiber.Map{
			"success": false,
			"field":   "email",
			"message": "No account found with this email",
		})
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return c.Status(401).JSON(fiber.Map{
			"success": false,
			"field":   "password",
			"message": "Incorrect password",
		})
	}

	sess, _ := store.Get(c)
	sess.Set("user_id", user.ID)
	sess.Set("user_name", user.Name)
	sess.Set("user_email", user.Email)
	sess.Save()

	return c.JSON(fiber.Map{
		"success":  true,
		"message":  "Welcome back, " + user.Name + "!",
		"redirect": "/dashboard",
	})
}

func handleRegisterPage(c *fiber.Ctx) error {
	sess, _ := store.Get(c)
	if sess.Get("user_id") != nil {
		return c.Redirect("/dashboard")
	}
	return c.Render("register", fiber.Map{
		"Title": "Register - Sakura Dreams",
	})
}

func handleRegister(c *fiber.Ctx) error {
	type RegisterRequest struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	var req RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "general",
			"message": "Invalid request format",
		})
	}

	name := strings.TrimSpace(req.Name)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	password := strings.TrimSpace(req.Password)

	if name == "" {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "name",
			"message": "Name is required",
		})
	}

	if len(name) < 2 {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "name",
			"message": "Name must be at least 2 characters",
		})
	}

	if email == "" {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "email",
			"message": "Email is required",
		})
	}

	emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	if !emailRegex.MatchString(email) {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "email",
			"message": "Please enter a valid email address",
		})
	}

	if password == "" {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "password",
			"message": "Password is required",
		})
	}

	if len(password) < 6 {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "password",
			"message": "Password must be at least 6 characters",
		})
	}

	var existingUser User
	if err := db.Where("email = ?", email).First(&existingUser).Error; err == nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"field":   "email",
			"message": "This email is already registered",
		})
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"success": false,
			"field":   "general",
			"message": "Server error, please try again",
		})
	}

	user := User{
		Name:     name,
		Email:    email,
		Password: string(hashedPassword),
	}

	if err := db.Create(&user).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"success": false,
			"field":   "general",
			"message": "Could not create account",
		})
	}

	sess, _ := store.Get(c)
	sess.Set("user_id", user.ID)
	sess.Set("user_name", user.Name)
	sess.Set("user_email", user.Email)
	sess.Save()

	return c.JSON(fiber.Map{
		"success":  true,
		"message":  "Account created successfully!",
		"redirect": "/dashboard",
	})
}

// Validate email availability (for registration)
func handleValidateEmail(c *fiber.Ctx) error {
	type Request struct {
		Email string `json:"email"`
	}

	var req Request
	if err := c.BodyParser(&req); err != nil {
		return c.JSON(fiber.Map{"valid": false, "message": "Invalid request"})
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))

	if email == "" {
		return c.JSON(fiber.Map{"valid": false, "message": "Email is required"})
	}

	emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	if !emailRegex.MatchString(email) {
		return c.JSON(fiber.Map{"valid": false, "message": "Invalid email format"})
	}

	var existingUser User
	if err := db.Where("email = ?", email).First(&existingUser).Error; err == nil {
		return c.JSON(fiber.Map{"valid": false, "message": "Email already taken"})
	}

	return c.JSON(fiber.Map{"valid": true, "message": "Email is available"})
}

// Validate email exists (for login)
func handleValidateEmailExists(c *fiber.Ctx) error {
	type Request struct {
		Email string `json:"email"`
	}

	var req Request
	if err := c.BodyParser(&req); err != nil {
		return c.JSON(fiber.Map{"valid": false, "message": "Invalid request"})
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))

	if email == "" {
		return c.JSON(fiber.Map{"valid": false, "message": "Email is required"})
	}

	emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	if !emailRegex.MatchString(email) {
		return c.JSON(fiber.Map{"valid": false, "message": "Invalid email format"})
	}

	var existingUser User
	if err := db.Where("email = ?", email).First(&existingUser).Error; err != nil {
		return c.JSON(fiber.Map{"valid": false, "message": "No account found"})
	}

	return c.JSON(fiber.Map{"valid": true, "message": "Account found"})
}

func handleDashboard(c *fiber.Ctx) error {
	sess, _ := store.Get(c)
	return c.Render("dashboard", fiber.Map{
		"Title":    "Dashboard - Sakura Dreams",
		"UserName": sess.Get("user_name"),
		"Email":    sess.Get("user_email"),
	})
}

func handleLogout(c *fiber.Ctx) error {
	sess, _ := store.Get(c)
	sess.Destroy()
	return c.Redirect("/login")
}

func authRequired(c *fiber.Ctx) error {
	sess, _ := store.Get(c)
	if sess.Get("user_id") == nil {
		return c.Redirect("/login")
	}
	return c.Next()
}
