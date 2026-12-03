CREATE TABLE online_stock (
    variant TEXT PRIMARY KEY NOT NULL,
    kg INTEGER NOT NULL DEFAULT 0 CHECK(typeof(kg) = 'integer' AND kg >= 0)
);
INSERT INTO online_stock (variant) VALUES ('bulat'), ('lonjong'), ('warna-warni-panjang');
