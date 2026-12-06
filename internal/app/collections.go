package app

import (
	"errors"
	"strings"
	"time"
)

type Collection struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Count    int     `json:"count"`
	MangaIDs []int64 `json:"mangaIds"`
}

var ErrBadName = errors.New("nombre de colección no válido")

func cleanName(n string) (string, error) {
	n = strings.TrimSpace(n)
	if n == "" || len([]rune(n)) > 40 {
		return "", ErrBadName
	}
	return n, nil
}

// Collections lists the user's lists with the manga ids in each.
func (a *App) Collections(userID int64) ([]Collection, error) {
	rows, err := a.DB.Query(`SELECT c.id, c.name, COALESCE(i.manga_id,0) FROM collections c
LEFT JOIN collection_items i ON i.collection_id=c.id WHERE c.user_id=? ORDER BY c.name COLLATE NOCASE, i.added_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Collection{}
	idx := map[int64]int{}
	for rows.Next() {
		var id, mid int64
		var name string
		if err := rows.Scan(&id, &name, &mid); err != nil {
			return nil, err
		}
		i, ok := idx[id]
		if !ok {
			out = append(out, Collection{ID: id, Name: name, MangaIDs: []int64{}})
			i = len(out) - 1
			idx[id] = i
		}
		if mid != 0 {
			out[i].MangaIDs = append(out[i].MangaIDs, mid)
			out[i].Count++
		}
	}
	return out, rows.Err()
}

func (a *App) CreateCollection(userID int64, name string) (int64, error) {
	name, err := cleanName(name)
	if err != nil {
		return 0, err
	}
	res, err := a.DB.Exec(`INSERT INTO collections(user_id,name,created_at) VALUES(?,?,?)`, userID, name, time.Now().Unix())
	if err != nil {
		return 0, errors.New("ya existe una colección con ese nombre")
	}
	return res.LastInsertId()
}

func (a *App) RenameCollection(userID, id int64, name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec(`UPDATE collections SET name=? WHERE id=? AND user_id=?`, name, id, userID)
	return err
}

func (a *App) DeleteCollection(userID, id int64) error {
	_, err := a.DB.Exec(`DELETE FROM collections WHERE id=? AND user_id=?`, id, userID)
	return err
}

// SetCollectionItem adds or removes a manga from a collection owned by the user.
func (a *App) SetCollectionItem(userID, id, mangaID int64, in bool) error {
	var n int
	if err := a.DB.QueryRow(`SELECT COUNT(*) FROM collections WHERE id=? AND user_id=?`, id, userID).Scan(&n); err != nil || n == 0 {
		return errors.New("colección no encontrada")
	}
	if in {
		_, err := a.DB.Exec(`INSERT OR IGNORE INTO collection_items(collection_id,manga_id,added_at) VALUES(?,?,?)`, id, mangaID, time.Now().Unix())
		return err
	}
	_, err := a.DB.Exec(`DELETE FROM collection_items WHERE collection_id=? AND manga_id=?`, id, mangaID)
	return err
}
