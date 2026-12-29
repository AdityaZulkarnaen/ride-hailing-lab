package driver

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	DB *pgxpool.Pool
	Locations
}

type Driver struct {
	ID     string `json:"id"`
	Name   string `json:"display_name"`
	Online bool   `json:"online"`
}

type View struct {
	Driver
	Location  *Position `json:"location"`
	Available bool      `json:"available"`
}

func (s Store) Create(ctx context.Context, name string, online bool) (Driver, error) {
	d := Driver{Name: name, Online: online}
	err := s.DB.QueryRow(ctx, "INSERT INTO drivers(run_id,display_name,online) VALUES($1,$2,$3) RETURNING id", s.RunID, name, online).Scan(&d.ID)
	return d, err
}

func (s Store) SetOnline(ctx context.Context, id string, online bool) (Driver, error) {
	d := Driver{ID: id, Online: online}
	err := s.DB.QueryRow(ctx, "UPDATE drivers SET online=$3 WHERE run_id=$1 AND id=$2 RETURNING display_name", s.RunID, id, online).Scan(&d.Name)
	return d, err
}

func (s Store) UpdateLocation(ctx context.Context, id string, p Position) error {
	var exists bool
	if err := s.DB.QueryRow(ctx, "SELECT true FROM drivers WHERE run_id=$1 AND id=$2", s.RunID, id).Scan(&exists); err != nil {
		return err
	}
	return s.Save(ctx, id, p)
}

// A nil filter is used by the dashboard. Matching passes GEOSEARCH IDs only.
func (s Store) List(ctx context.Context, ids []string) ([]View, error) {
	rows, err := s.DB.Query(ctx, `SELECT d.id, d.display_name,d.online,
 d.online AND NOT EXISTS(SELECT 1 FROM orders WHERE driver_id=d.id AND status IN ('MATCHED','PICKED_UP'))
 FROM drivers d WHERE d.run_id=$1 AND ($2::text[] IS NULL OR d.id=ANY($2::text[]::uuid[])) ORDER BY d.id`, s.RunID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	views := []View{}
	keys := []string{}
	for rows.Next() {
		var v View
		if err := rows.Scan(&v.ID, &v.Name, &v.Online, &v.Available); err != nil {
			return nil, err
		}
		if ids != nil && !v.Available {
			continue
		}
		views = append(views, v)
		keys = append(keys, v.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	positions, err := s.Read(ctx, keys)
	if err != nil {
		return nil, err
	}
	for i := range views {
		p, ok := positions[views[i].ID]
		if ok {
			views[i].Location = &p
		}
		views[i].Available = views[i].Available && ok
	}
	return views, nil
}
