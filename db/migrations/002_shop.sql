CREATE TABLE IF NOT EXISTS shop (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    name TEXT NOT NULL,
    street TEXT NOT NULL,
    area TEXT NOT NULL,
    plus_code TEXT NOT NULL,
    maps_url TEXT NOT NULL
);
INSERT INTO shop (id, name, street, area, plus_code, maps_url)
VALUES (1, 'Kerupuk Atom Narita', 'Jl. Jend. Sudirman, Moro', 'Kabupaten Karimun, Kepulauan Riau 29663', 'QP35+5VX', 'https://maps.app.goo.gl/XA1im9bhXS4HT4hD6?g_st=ic')
ON CONFLICT(id) DO NOTHING;
