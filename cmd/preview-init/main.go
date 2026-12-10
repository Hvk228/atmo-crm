package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/freefsm-project/freefsm/internal/config"
	"github.com/freefsm-project/freefsm/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx := context.Background()
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := database.Connect(ctx, cfg.DSN())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(ctx, database.MigrationFS()); err != nil {
		log.Fatal(err)
	}
	if err := provisionPreview(ctx, db.Pool); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Preview schema, fictional company and sample job are ready.")
}

func provisionPreview(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var companyID int64
	err = tx.QueryRow(ctx, `SELECT id FROM companies WHERE slug='atmo-preview'`).Scan(&companyID)
	if errors.Is(err, pgx.ErrNoRows) {
		var legacyCount int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM companies WHERE slug='legacy'`).Scan(&legacyCount); err != nil {
			return err
		}
		if legacyCount != 1 {
			return fmt.Errorf("preview database already contains a different company")
		}
		err = tx.QueryRow(ctx, `UPDATE companies SET name='ATMO CRM Preview',slug='atmo-preview' WHERE slug='legacy' RETURNING id`).Scan(&companyID)
	}
	if err != nil {
		return err
	}
	var settingsCount int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM company_settings WHERE company_id=$1`, companyID).Scan(&settingsCount); err != nil {
		return err
	}
	if settingsCount == 0 {
		var unassigned int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM company_settings WHERE company_id IS NULL`).Scan(&unassigned); err != nil {
			return err
		}
		if unassigned != 1 {
			return fmt.Errorf("expected one unassigned company settings record, found %d", unassigned)
		}
		if _, err = tx.Exec(ctx, `UPDATE company_settings SET company_id=$1,business_name='ATMO CRM Preview',timezone='Europe/Moscow' WHERE company_id IS NULL`, companyID); err != nil {
			return err
		}
	} else if settingsCount == 1 {
		if _, err = tx.Exec(ctx, `UPDATE company_settings SET business_name='ATMO CRM Preview',timezone='Europe/Moscow' WHERE company_id=$1`, companyID); err != nil {
			return err
		}
	} else {
		return fmt.Errorf("expected one company settings record, found %d", settingsCount)
	}

	var workflowID int64
	err = tx.QueryRow(ctx, `SELECT id FROM status_workflows WHERE company_id=$1 AND object_type='job' LIMIT 1`, companyID).Scan(&workflowID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `INSERT INTO status_workflows(company_id,name,object_type) VALUES($1,'Заявки','job') RETURNING id`, companyID).Scan(&workflowID)
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `SELECT seed_atmo_job_categories($1)`, workflowID); err != nil {
		return err
	}

	var customerID int64
	err = tx.QueryRow(ctx, `SELECT id FROM customers WHERE company_id=$1 AND email='demo@example.test' LIMIT 1`, companyID).Scan(&customerID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `INSERT INTO customers(company_id,first_name,last_name,display_name,email,phone,status,account_type,notes)
VALUES($1,'Демо','Клиент','Демо-клиент (вымышленный)','demo@example.test','+1-202-555-0100','customer','individual','Вымышленные данные для демонстрации; не реальный клиент.') RETURNING id`, companyID).Scan(&customerID)
	}
	if err != nil {
		return err
	}
	var jobCount int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE company_id=$1 AND customer_id=$2 AND subtitle='PREVIEW-SAMPLE'`, companyID, customerID).Scan(&jobCount); err != nil {
		return err
	}
	if jobCount == 0 {
		var statusID int64
		if err = tx.QueryRow(ctx, `SELECT s.id FROM statuses s JOIN status_workflows w ON w.id=s.workflow_id
WHERE s.company_id=$1 AND w.company_id=$1 AND w.object_type='job' AND s.category_key='job:new' AND s.is_category_default LIMIT 1`, companyID).Scan(&statusID); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO jobs(company_id,customer_id,job_type,subtitle,status_id,billing_type,notes)
VALUES($1,$2,'Демонстрационная заявка','PREVIEW-SAMPLE',$3,'flat_rate','Тестовая заявка. Данные полностью вымышлены.')`, companyID, customerID, statusID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
