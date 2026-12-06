package app

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrBadCredentials = errors.New("usuario o contraseña incorrectos")
	ErrNotFound       = errors.New("not found")
	ErrPending        = errors.New("tu cuenta está pendiente de aprobación")
	ErrExists         = errors.New("el usuario ya existe")
)

const SessionTTL = 30 * 24 * time.Hour

func (a *App) CountUsers() (int, error) {
	var n int
	err := a.DB.QueryRow("SELECT COUNT(*) FROM users").Scan(&n)
	return n, err
}

func validCreds(username, password string) error {
	username = strings.TrimSpace(username)
	if len(username) < 3 || len(username) > 32 {
		return errors.New("el usuario debe tener entre 3 y 32 caracteres")
	}
	if len(password) < 8 {
		return errors.New("la contraseña debe tener al menos 8 caracteres")
	}
	if len(password) > 72 {
		return errors.New("la contraseña es demasiado larga (máx. 72)")
	}
	return nil
}

func (a *App) CreateUser(username, password, role string) (*User, error) {
	if role != "admin" {
		role = "user"
	}
	return a.createUser(username, password, role, Prefs{"languages": a.Cfg.DefaultLangs})
}

func (a *App) RequestAccount(username, password, language string) (*User, error) {
	content := language
	switch language {
	case "en", "es", "pt", "fr", "it", "ja":
	case "es-la", "pt-br":
		content, _, _ = strings.Cut(language, "-")
	default:
		return nil, errors.New("selecciona un idioma válido para los mangas")
	}
	prefs := Prefs{"languages": []string{language}, "contentLang": content}
	return a.createUser(username, password, "pending", prefs)
}

func (a *App) ApproveAccount(id int64) error {
	result, err := a.DB.Exec("UPDATE users SET role='user' WHERE id=? AND role='pending'", id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrNotFound
	}
	return err
}

func (a *App) createUser(username, password, role string, prefs Prefs) (*User, error) {
	username = strings.TrimSpace(username)
	if err := validCreds(username, password); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 11)
	if err != nil {
		return nil, err
	}
	prefsJSON, _ := json.Marshal(prefs)
	now := time.Now().Unix()
	res, err := a.DB.Exec(`INSERT INTO users(username,pass_hash,role,prefs,created_at) VALUES(?,?,?,?,?)`,
		username, string(hash), role, string(prefsJSON), now)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, ErrExists
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &User{ID: id, Username: username, Role: role, Created: now}, nil
}

func (a *App) Authenticate(username, password string) (*User, error) {
	var u User
	var hash string
	err := a.DB.QueryRow(`SELECT id,username,role,created_at,pass_hash FROM users WHERE username=?`,
		strings.TrimSpace(username)).Scan(&u.ID, &u.Username, &u.Role, &u.Created, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		// burn comparable time to avoid user enumeration by timing
		_ = bcrypt.CompareHashAndPassword([]byte("$2a$11$0000000000000000000000.000000000000000000000000000000"), []byte(password))
		return nil, ErrBadCredentials
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return nil, ErrBadCredentials
	}
	if u.Role == "pending" {
		return nil, ErrPending
	}
	return &u, nil
}

func (a *App) SetPassword(username, password string) error {
	if err := validCreds(username, password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 11)
	if err != nil {
		return err
	}
	res, err := a.DB.Exec(`UPDATE users SET pass_hash=? WHERE username=?`, string(hash), strings.TrimSpace(username))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("el usuario %q no existe", username)
	}
	return nil
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// CreateSession returns a new opaque token (only its hash is stored).
func (a *App) CreateSession(userID int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	_, err := a.DB.Exec(`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES(?,?,?)`,
		hashToken(tok), userID, time.Now().Add(SessionTTL).Unix())
	return tok, err
}

func (a *App) UserBySession(tok string) (*User, error) {
	var u User
	err := a.DB.QueryRow(`SELECT u.id,u.username,u.role,u.created_at,COALESCE(u.email,''),u.email_verified FROM sessions s JOIN users u ON u.id=s.user_id
		WHERE s.token_hash=? AND s.expires_at>? AND u.role<>'pending'`, hashToken(tok), time.Now().Unix()).
		Scan(&u.ID, &u.Username, &u.Role, &u.Created, &u.Email, &u.Verified)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}

func (a *App) DeleteSession(tok string) {
	_, _ = a.DB.Exec(`DELETE FROM sessions WHERE token_hash=?`, hashToken(tok))
}

func (a *App) PurgeSessions() {
	_, _ = a.DB.Exec(`DELETE FROM sessions WHERE expires_at<?`, time.Now().Unix())
}

func (a *App) ListUsers() ([]User, error) {
	rows, err := a.DB.Query(`SELECT id,username,role,created_at,COALESCE(email,''),email_verified FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		var ver int
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.Created, &u.Email, &ver); err != nil {
			return nil, err
		}
		u.Verified = ver == 1
		u.Locked = u.Email != "" && a.IsProtectedEmail(u.Email)
		if u.Locked {
			u.Email = "" // los correos de los administradores permanentes son internos: no se muestran
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (a *App) DeleteUser(id int64) error {
	var role string
	var email *string
	if err := a.DB.QueryRow(`SELECT role,email FROM users WHERE id=?`, id).Scan(&role, &email); err != nil {
		return ErrNotFound
	}
	if email != nil && a.IsProtectedEmail(*email) {
		return errors.New("esta cuenta de administrador está protegida y no se puede eliminar")
	}
	if role == "admin" {
		var admins int
		_ = a.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role='admin'`).Scan(&admins)
		if admins <= 1 {
			return errors.New("no se puede eliminar al último administrador")
		}
	}
	_, err := a.DB.Exec(`DELETE FROM users WHERE id=?`, id)
	return err
}

func (a *App) GetPrefs(userID int64) Prefs {
	var raw string
	if err := a.DB.QueryRow(`SELECT prefs FROM users WHERE id=?`, userID).Scan(&raw); err != nil {
		return Prefs{"languages": a.Cfg.DefaultLangs}
	}
	return parsePrefs(raw)
}

func (a *App) SetPrefs(userID int64, p Prefs) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if len(b) > 16<<10 {
		return errors.New("preferencias demasiado grandes")
	}
	_, err = a.DB.Exec(`UPDATE users SET prefs=? WHERE id=?`, string(b), userID)
	return err
}

// ChangePassword verifies the current password before setting a new one.
func (a *App) ChangePassword(userID int64, current, next string) error {
	var username, hash string
	if err := a.DB.QueryRow(`SELECT username,pass_hash FROM users WHERE id=?`, userID).Scan(&username, &hash); err != nil {
		return ErrNotFound
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		return errors.New("la contraseña actual no es correcta")
	}
	if err := validCreds(username, next); err != nil {
		return err
	}
	return a.SetPassword(username, next)
}

// SetRole changes a user's role between "user" and "admin". Permanent admins cannot be demoted and the last admin is kept.
func (a *App) SetRole(id int64, role string) error {
	if role != "user" && role != "admin" {
		return errors.New("rol no válido")
	}
	var cur string
	var email *string
	if err := a.DB.QueryRow(`SELECT role,email FROM users WHERE id=?`, id).Scan(&cur, &email); err != nil {
		return ErrNotFound
	}
	if cur == "pending" {
		return errors.New("primero aprueba la cuenta")
	}
	if role == "user" && cur == "admin" {
		if email != nil && a.IsProtectedEmail(*email) {
			return errors.New("esta cuenta de administrador está protegida")
		}
		var admins int
		_ = a.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role='admin'`).Scan(&admins)
		if admins <= 1 {
			return errors.New("debe quedar al menos un administrador")
		}
	}
	_, err := a.DB.Exec(`UPDATE users SET role=? WHERE id=?`, role, id)
	return err
}
