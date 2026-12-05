-- Keep a private copy so this schema/data transformation can be rolled back.
CREATE SCHEMA demand_migration_backup;
CREATE TABLE demand_migration_backup.demand_sales_v3 AS
SELECT * FROM demand_sales;
CREATE TABLE demand_migration_backup.demand_writeoffs_v3 AS
SELECT * FROM demand_writeoffs;

CREATE TABLE demand_sales_minimal (
    sale_date DATE NOT NULL,
    dow TEXT NOT NULL,
    sku TEXT NOT NULL CHECK (length(trim(sku)) > 0),
    qty NUMERIC(14, 3) NOT NULL CHECK (qty >= 0),
    PRIMARY KEY (sale_date, sku)
);

INSERT INTO demand_sales_minimal (sale_date, dow, sku, qty)
SELECT
    sale_date,
    CASE EXTRACT(ISODOW FROM sale_date)::INT
        WHEN 1 THEN 'Пн' WHEN 2 THEN 'Вт' WHEN 3 THEN 'Ср'
        WHEN 4 THEN 'Чт' WHEN 5 THEN 'Пт' WHEN 6 THEN 'Сб' WHEN 7 THEN 'Вс'
    END,
    sku,
    SUM(qty)
FROM demand_sales
GROUP BY sale_date, sku;

CREATE TABLE demand_writeoffs_minimal (
    writeoff_date DATE NOT NULL,
    dow TEXT NOT NULL,
    sku TEXT NOT NULL CHECK (length(trim(sku)) > 0),
    qty NUMERIC(14, 3) NOT NULL CHECK (qty >= 0),
    PRIMARY KEY (writeoff_date, sku)
);

INSERT INTO demand_writeoffs_minimal (writeoff_date, dow, sku, qty)
SELECT
    writeoff_date,
    CASE EXTRACT(ISODOW FROM writeoff_date)::INT
        WHEN 1 THEN 'Пн' WHEN 2 THEN 'Вт' WHEN 3 THEN 'Ср'
        WHEN 4 THEN 'Чт' WHEN 5 THEN 'Пт' WHEN 6 THEN 'Сб' WHEN 7 THEN 'Вс'
    END,
    sku,
    SUM(qty)
FROM demand_writeoffs
GROUP BY writeoff_date, sku;

DROP TABLE demand_writeoffs;
DROP TABLE demand_sales;
ALTER TABLE demand_sales_minimal RENAME TO demand_sales;
ALTER TABLE demand_writeoffs_minimal RENAME TO demand_writeoffs;
