INSERT INTO online_stock (variant, kg) VALUES ('warna-warna-bulat', 0)
ON CONFLICT (variant) DO NOTHING;
