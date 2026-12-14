CREATE TABLE bench_products(id integer PRIMARY KEY, price integer NOT NULL, name text NOT NULL);
INSERT INTO bench_products SELECT id, id % 1000, 'item-' || id FROM generate_series(1,100000) AS id;
VACUUM ANALYZE bench_products;
