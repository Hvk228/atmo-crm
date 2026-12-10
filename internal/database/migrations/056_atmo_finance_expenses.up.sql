ALTER TABLE jobs ADD CONSTRAINT jobs_id_company_unique UNIQUE (id, company_id);

CREATE TABLE finance_expenses (
    id BIGSERIAL PRIMARY KEY,
    company_id BIGINT NOT NULL REFERENCES companies(id),
    category TEXT NOT NULL CHECK (category IN ('materials','master_payout','transport','advertising','tools_equipment','other')),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    paid_on DATE NOT NULL,
    comment TEXT NOT NULL DEFAULT '',
    responsible_user_id BIGINT NOT NULL,
    payee_user_id BIGINT,
    job_id BIGINT,
    created_by_user_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (id, company_id),
    CHECK ((category = 'master_payout') = (payee_user_id IS NOT NULL)),
    FOREIGN KEY (responsible_user_id, company_id) REFERENCES users(id, company_id),
    FOREIGN KEY (payee_user_id, company_id) REFERENCES users(id, company_id),
    FOREIGN KEY (created_by_user_id, company_id) REFERENCES users(id, company_id),
    FOREIGN KEY (job_id, company_id) REFERENCES jobs(id, company_id)
);

CREATE INDEX finance_expenses_company_paid_idx ON finance_expenses(company_id, paid_on DESC, id DESC);
CREATE INDEX finance_expenses_company_category_paid_idx ON finance_expenses(company_id, category, paid_on DESC);
CREATE INDEX finance_expenses_company_payee_paid_idx ON finance_expenses(company_id, payee_user_id, paid_on DESC) WHERE payee_user_id IS NOT NULL;
CREATE INDEX finance_expenses_company_job_idx ON finance_expenses(company_id, job_id) WHERE job_id IS NOT NULL;

CREATE FUNCTION reject_finance_expense_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'finance expense entries are append-only';
END $$;
CREATE TRIGGER finance_expenses_immutable BEFORE UPDATE OR DELETE ON finance_expenses
FOR EACH ROW EXECUTE FUNCTION reject_finance_expense_mutation();

COMMENT ON TABLE finance_expenses IS 'Append-only ATMO cash expense ledger. Master payouts are expenses with payee_user_id and category master_payout.';
COMMENT ON COLUMN finance_expenses.paid_on IS 'Local business date on which cash expense was paid.';
